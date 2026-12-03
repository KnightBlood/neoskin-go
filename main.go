package main

import (
	laravel "go.laravel.com"

	"neoskin/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
