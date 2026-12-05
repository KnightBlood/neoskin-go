package controllers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"image/png"
	nethttp "net/http"
	"os"
	"strings"

	httpctx "neoskin/app/http/httpctx"

	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	localeMiddleware "neoskin/app/http/middleware"
	"neoskin/internal/auth"
	"neoskin/internal/i18n"
	"neoskin/internal/model"
	"neoskin/internal/php"
	"neoskin/internal/plugin"
	"neoskin/internal/repo"
	"neoskin/internal/service"
	"neoskin/internal/view"
)

type SkinlibController struct{}

func NewSkinlibController() *SkinlibController {
	return &SkinlibController{}
}

type textureJSON struct {
	TID      int    `json:"tid"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Hash     string `json:"hash"`
	Size     int    `json:"size"`
	Uploader int    `json:"uploader"`
	Public   bool   `json:"public"`
	UploadAt string `json:"upload_at"`
	Likes    int    `json:"likes"`
	Model    string `json:"model"`
}

func toTextureJSON(texture model.Texture) textureJSON {
	return textureJSON{
		TID: texture.Tid, Name: texture.Name, Type: texture.Type, Hash: texture.Hash,
		Size: texture.Size, Uploader: texture.Uploader, Public: texture.Public,
		UploadAt: texture.UploadAt, Likes: texture.Likes, Model: texture.TextureModel(),
	}
}

type libraryRowJSON struct {
	TID      int    `json:"tid"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Uploader int    `json:"uploader"`
	Public   bool   `json:"public"`
	Likes    int    `json:"likes"`
	Nickname string `json:"nickname"`
}

// Library 处理 GET /skinlib/list。
func (r *SkinlibController) Library(ctx httpctx.Context) *web.Response {
	user, _ := currentUser(ctx)

	filter := ctx.Request().Input("filter", "skin")
	keyword := ctx.Request().Input("keyword")
	sortBy := ctx.Request().Input("sort", "time")
	uploader := ctx.Request().InputInt("uploader")
	page := ctx.Request().InputInt("page", 1)
	if page < 1 {
		page = 1
	}
	perPage := 20
	viewerUID := 0
	admin := false
	if user != nil {
		viewerUID = user.UID
		admin = user.IsAdmin()
	}

	textures := repo.NewTextureRepository(ctx.Raw())
	total, err := textures.LibraryCount(filter, keyword, uploader, viewerUID, admin)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	lastPage := (total + perPage - 1) / perPage
	if lastPage < 1 {
		lastPage = 1
	}
	offset := (page - 1) * perPage
	rows, err := textures.LibraryPage(filter, keyword, sortBy, uploader, viewerUID, admin,
		perPage, offset)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	data := make([]libraryRowJSON, 0, len(rows))
	for _, row := range rows {
		data = append(data, libraryRowJSON{
			TID: row.TID, Name: row.Name, Type: row.Type, Uploader: row.Uploader,
			Public: row.Public, Likes: row.Likes, Nickname: row.Nickname,
		})
	}

	path := "http://" + ctx.Request().Host() + ctx.Request().Path()
	var from, to any
	if len(data) > 0 {
		from = offset + 1
		to = offset + len(data)
	}

	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"current_page":   page,
		"data":           data,
		"first_page_url": pageURL(path, 1),
		"from":           from,
		"last_page":      lastPage,
		"last_page_url":  pageURL(path, lastPage),
		"links":          paginationLinks(path, page, lastPage),
		"next_page_url":  nextPageURL(path, page, lastPage),
		"path":           path,
		"per_page":       perPage,
		"prev_page_url":  prevPageURL(path, page),
		"to":             to,
		"total":          total,
	})
}

// Info 处理 GET /skinlib/info/{texture}、/texture/{texture}。
func (r *SkinlibController) Info(ctx httpctx.Context) *web.Response {
	texture, user, resp := r.textureForView(ctx)
	if resp != nil {
		return resp
	}
	if !texture.Public && (user == nil ||
		(user.UID != texture.Uploader && !user.IsAdmin())) {
		return ctx.Response().String(nethttp.StatusForbidden, "This texture is private.")
	}
	return ctx.Response().Json(nethttp.StatusOK, toTextureJSON(*texture))
}

// Show 处理 GET /skinlib/show/{texture}（当前返回详情 JSON，模板后替换）。
func (r *SkinlibController) Show(ctx httpctx.Context) *web.Response {
	return r.Info(ctx)
}

// skinlibShell 构建皮肤库页面公共数据（顶部导航 + 页脚）。
func (r *SkinlibController) skinlibShell(ctx httpctx.Context, titleKey string,
	extra map[string]any) (*view.SkinlibData, *i18n.Translator, *web.Response) {
	options := service.NewOption(ctx.Raw())
	locale := localeMiddleware.LocaleOf(ctx)
	translator := i18n.New(locale, repo.NewLanguageLineRepository(ctx.Raw()).Overrides(locale))
	siteName := localizedOption(options, "site_name", locale, "NeoSkin")
	navbarColor := options.Get("navbar_color")
	if navbarColor == "" {
		navbarColor = "cyan"
	}
	user, _, _ := auth.CurrentUser(ctx.Raw(), repo.NewUserRepository(ctx.Raw()))

	extraJSON, _ := json.Marshal(extra)
	data := &view.SkinlibData{
		BaseData:        buildBaseData(ctx, options, locale, siteName),
		Title:           translator.Trans(titleKey),
		NavbarColor:     navbarColor,
		ColorMode:       view.ColorMode(navbarColor),
		Languages:       languageOptions(ctx, locale),
		CurrentLanguage: i18n.Name(locale),
		ExtraJSON:       template.JS(extraJSON),
	}
	if user != nil {
		data.LoggedIn = true
		data.Nickname = user.Nickname
		if data.Nickname == "" {
			data.Nickname = user.Email
		}
		data.IsAdmin = user.IsAdmin()
		data.AvatarURL = fmt.Sprintf("/avatar/%d?size=36", user.Avatar)
		data.AvatarPNGURL = fmt.Sprintf("/avatar/%d?size=36&png=1", user.Avatar)
	}
	return data, translator, nil
}

func renderSkinlibPage(ctx httpctx.Context, name string, data *view.SkinlibData,
	translator *i18n.Translator) *web.Response {
	body, err := renderPage(ctx, translator, name, data)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Data(nethttp.StatusOK, "text/html; charset=utf-8", body)
}

// IndexPage 处理 GET /skinlib（浏览页，数据由前端调用 /skinlib/list）。
func (r *SkinlibController) IndexPage(ctx httpctx.Context) *web.Response {
	user, _ := currentUser(ctx)
	uid := 0
	if user != nil {
		uid = user.UID
	}
	data, translator, resp := r.skinlibShell(ctx, "general.skinlib",
		map[string]any{"currentUid": uid})
	if resp != nil {
		return resp
	}
	return renderSkinlibPage(ctx, "skinlib_index", data, translator)
}

// ShowPage 处理 GET /skinlib/show/{texture}。
func (r *SkinlibController) ShowPage(ctx httpctx.Context) *web.Response {
	textures := repo.NewTextureRepository(ctx.Raw())
	texture, err := textures.FindByTid(ctx.Request().RouteInt("texture"))
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if texture == nil || !textureExists(ctx, texture.Hash) {
		return ctx.Response().String(nethttp.StatusNotFound, "Not Found")
	}

	user, _ := currentUser(ctx)
	uid, admin := 0, false
	if user != nil {
		uid, admin = user.UID, user.IsAdmin()
	}
	options := service.NewOption(ctx.Raw())
	data, translator, resp := r.skinlibShell(ctx, "skinlib.show.title", map[string]any{
		"download":   options.Bool("allow_downloading_texture", true),
		"currentUid": uid,
		"admin":      admin,
	})
	if resp != nil {
		return resp
	}
	data.Title = texture.Name
	return renderSkinlibPage(ctx, "skinlib_show", data, translator)
}

// UploadPage 处理 GET /skinlib/upload（需要登录且邮箱已验证）。
func (r *SkinlibController) UploadPage(ctx httpctx.Context) *web.Response {
	user, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Redirect(nethttp.StatusFound, "/auth/login")
	}
	options := service.NewOption(ctx.Raw())
	if options.Bool("require_verification", false) && !user.Verified {
		// PHP CheckUserVerified：abort(403, trans('auth.check.verified'))。
		return ctx.Response().String(nethttp.StatusForbidden, t(ctx, "auth.check.verified"))
	}

	locale := localeMiddleware.LocaleOf(ctx)
	translator := i18n.New(locale, repo.NewLanguageLineRepository(ctx.Raw()).Overrides(locale))
	rule := translator.Trans("skinlib.upload.name-rule")
	if regexpValue := options.Get("texture_name_regexp"); regexpValue != "" {
		rule = translator.Trans("skinlib.upload.name-rule-regexp",
			map[string]string{"regexp": regexpValue})
	}
	policy := localizedOption(options, "content_policy", locale, "")
	data, translator, resp := r.skinlibShell(ctx, "skinlib.upload.title", map[string]any{
		"rule": rule,
		"privacyNotice": translator.Trans("skinlib.upload.private-score-notice",
			map[string]string{"score": options.Get("private_score_per_storage")}),
		"score":          user.Score,
		"scorePublic":    options.Int("score_per_storage", 0),
		"scorePrivate":   options.Int("private_score_per_storage", 0),
		"closetItemCost": options.Int("score_per_closet_item", 0),
		"award":          options.Int("score_award_per_texture", 0),
		"contentPolicy":  renderCommunication(policy, ""),
	})
	if resp != nil {
		return resp
	}
	return renderSkinlibPage(ctx, "skinlib_upload", data, translator)
} // Delete 处理 DELETE /texture/{texture}。
func (r *SkinlibController) Delete(ctx httpctx.Context) *web.Response {
	texture, user, resp := r.textureForManage(ctx)
	if resp != nil {
		return resp
	}
	_ = user

	textures := repo.NewTextureRepository(ctx.Raw())
	plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventTextureDeleting, Payload: texture.Tid})
	count, _ := textures.CountByHash(texture.Hash)
	if count <= 1 {
		_ = textureDelete(ctx, texture.Hash)
	}
	if err := textures.DeleteByTid(texture.Tid); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "skinlib.delete.success"),
	})
}

// Privacy 处理 PUT /texture/{texture}/privacy。
func (r *SkinlibController) Privacy(ctx httpctx.Context) *web.Response {
	texture, _, resp := r.textureForManage(ctx)
	if resp != nil {
		return resp
	}
	options := service.NewOption(ctx.Raw())
	users := repo.NewUserRepository(ctx.Raw())
	textures := repo.NewTextureRepository(ctx.Raw())

	uploader, err := users.FindByID(texture.Uploader)
	if err != nil || uploader == nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, "uploader not found")
	}
	publicCost := options.Int("score_per_storage", 0)
	privateCost := options.Int("private_score_per_storage", 10)
	diff := texture.Size * (privateCost - publicCost)
	if texture.Public {
		diff = -diff
		if options.Bool("take_back_scores_after_deletion", true) {
			diff -= options.Int("score_award_per_texture", 0)
		}
	}
	if uploader.Score+diff < 0 {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "skinlib.upload.lack-score"),
		})
	}

	if !texture.Public {
		if duplicated, _ := textures.FindByHash(texture.Hash); duplicated != nil && duplicated.Public {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 2, "message": t(ctx, "skinlib.upload.repeated"),
				"data": httpctx.Json{"tid": duplicated.Tid},
			})
		}
	}

	privacyLabel := t(ctx, "general.private")
	if !texture.Public {
		privacyLabel = t(ctx, "general.public")
	}
	if err := users.UpdateScore(uploader.UID, uploader.Score+diff); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if err := textures.UpdatePublic(texture.Tid, !texture.Public); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "skinlib.privacy.success", "privacy", privacyLabel),
	})
}

// Rename 处理 PUT /texture/{texture}/name。
func (r *SkinlibController) Rename(ctx httpctx.Context) *web.Response {
	texture, _, resp := r.textureForManage(ctx)
	if resp != nil {
		return resp
	}
	// PHP：'name' => required（配置了 texture_name_regexp 时再加 regex）。
	vr := vRules(ctx)
	form := struct {
		Name string `json:"name"`
	}{Name: ctx.Request().Input("name")}
	errs, verr := vForm(ctx, &form, rule.Field(&form.Name, vr.Required("name")))
	if verr != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, verr.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	name := form.Name
	if err := repo.NewTextureRepository(ctx.Raw()).UpdateName(texture.Tid, name); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "skinlib.rename.success", "name", name),
	})
}

// Type 处理 PUT /texture/{texture}/type。
func (r *SkinlibController) Type(ctx httpctx.Context) *web.Response {
	texture, _, resp := r.textureForManage(ctx)
	if resp != nil {
		return resp
	}
	// PHP：'type' => required|in:steve,alex,cape。
	vr := vRules(ctx)
	form := struct {
		Type string `json:"type"`
	}{Type: ctx.Request().Input("type")}
	errs, verr := vForm(ctx, &form,
		rule.Field(&form.Type, vr.Required("type"), vr.In("type", "steve", "alex", "cape")),
	)
	if verr != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, verr.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	textureType := form.Type
	if err := repo.NewTextureRepository(ctx.Raw()).UpdateType(texture.Tid, textureType); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "skinlib.model.success", "model", textureType),
	})
}

func (r *SkinlibController) textureForView(ctx httpctx.Context) (*model.Texture, *model.User, *web.Response) {
	user, err := currentUser(ctx)
	if err != nil {
		return nil, nil, ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	tid := ctx.Request().RouteInt("texture")
	texture, err := repo.NewTextureRepository(ctx.Raw()).FindByTid(tid)
	if err != nil {
		return nil, nil, ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if texture == nil {
		return nil, nil, ctx.Response().String(nethttp.StatusNotFound, "Not Found")
	}
	return texture, user, nil
}

func (r *SkinlibController) textureForManage(ctx httpctx.Context) (*model.Texture, *model.User, *web.Response) {
	texture, user, resp := r.textureForView(ctx)
	if resp != nil {
		return nil, nil, resp
	}
	if user == nil {
		return nil, nil, ctx.Response().Json(nethttp.StatusUnauthorized,
			httpctx.Json{"message": "Unauthenticated."})
	}
	if denied := requireVerified(ctx, user, service.NewOption(ctx.Raw())); denied != nil {
		return nil, nil, denied
	}
	if user.UID != texture.Uploader && !user.IsAdmin() {
		return nil, nil, ctx.Response().Json(nethttp.StatusForbidden,
			httpctx.Json{"code": 1, "message": t(ctx, "skinlib.no-permission")})
	}
	return texture, user, nil
}

// Upload 处理 POST /texture（multipart：file/name/type/public）。
func (r *SkinlibController) Upload(ctx httpctx.Context) *web.Response {
	user, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}
	if denied := requireVerified(ctx, user, service.NewOption(ctx.Raw())); denied != nil {
		return denied
	}

	name := strings.TrimSpace(ctx.Request().Input("name"))
	publicValue := ctx.Request().Input("public")
	// PHP：'name' => required，'type' => required|in:steve,alex,cape，
	// 'file' => required|mimes:png|max:<max_upload_file_size>。
	vr := vRules(ctx)
	form := struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}{
		Name: name,
		Type: ctx.Request().Input("type"),
	}
	errs, verr := vForm(ctx, &form,
		rule.Field(&form.Name, vr.Required("name")),
		rule.Field(&form.Type, vr.Required("type"), vr.In("type", "steve", "alex", "cape")),
	)
	if verr != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, verr.Error())
	}
	name = form.Name
	textureType := form.Type

	upload, fileErr := ctx.Request().File("file")
	if fileErr != nil || upload == nil {
		errs.Add("file", vMsg(ctx, "required", "file"))
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}

	data, err := os.ReadFile(upload.File())
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	options := service.NewOption(ctx.Raw())
	maxSize := options.Int("max_upload_file_size", 1024) * 1024
	if maxSize > 0 && len(data) > maxSize {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": fmt.Sprintf("File is too large (max %d KB).", maxSize/1024),
		})
	}

	image, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return vFailOne(ctx, "file", vMsg(ctx, "mimes", "file", "values", "png"))
	}
	width := image.Bounds().Dx()
	height := image.Bounds().Dy()
	maxWidth := options.Int("max_texture_width", 8192)
	if width > maxWidth {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code":    1,
			"message": t(ctx, "skinlib.upload.too-wide", "width", fmt.Sprint(width), "maxWidth", fmt.Sprint(maxWidth)),
		})
	}
	if width%64 != 0 || height%32 != 0 {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "skinlib.upload.invalid-size", "type", textureType, "width", fmt.Sprint(width), "height", fmt.Sprint(height)),
		})
	}
	ratio := float64(width) / float64(height)
	if textureType == "cape" {
		if ratio != 2 {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "skinlib.upload.invalid-size", "type", textureType, "width", fmt.Sprint(width), "height", fmt.Sprint(height)),
			})
		}
	} else if (ratio != 2 && ratio != 1) || (textureType == "alex" && ratio == 2) {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "skinlib.upload.invalid-size", "type", textureType, "width", fmt.Sprint(width), "height", fmt.Sprint(height)),
		})
	}

	var sanitized bytes.Buffer
	if err := png.Encode(&sanitized, image); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	body := sanitized.Bytes()
	hash := php.Sha256Hex(body)

	textures := repo.NewTextureRepository(ctx.Raw())
	if duplicated, _ := textures.FindPublicOrMine(hash, user.UID); duplicated != nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 2, "message": t(ctx, "skinlib.upload.repeated"),
			"data": httpctx.Json{"tid": duplicated.Tid},
		})
	}

	isPublic := publicValue == "1" || strings.EqualFold(publicValue, "true") ||
		strings.EqualFold(publicValue, "on")
	fileSize := (len(body) + 1023) / 1024
	cost := fileSize
	if isPublic {
		cost *= options.Int("score_per_storage", 0)
	} else {
		cost *= options.Int("private_score_per_storage", 10)
	}
	cost += options.Int("score_per_closet_item", 0)
	cost -= options.Int("score_award_per_texture", 0)
	if user.Score < cost {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "skinlib.upload.lack-score"),
		})
	}

	tid, err := textures.Insert(name, textureType, hash, fileSize, user.UID, isPublic, php.Now())
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if !textureExists(ctx, hash) {
		if err := textureWrite(ctx, hash, body); err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
	}
	if err := repo.NewClosetRepository(ctx.Raw()).Add(user.UID, tid, name); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if err := repo.NewUserRepository(ctx.Raw()).UpdateScore(user.UID, user.Score-cost); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "skinlib.upload.success", "name", name),
		"data": httpctx.Json{"tid": tid},
	})
}
