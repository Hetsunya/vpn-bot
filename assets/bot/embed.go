// Package banners contains the photo headers shipped with the bot.
package banners

import "embed"

//go:embed main.png plans.png payment.png subscription.png servers.png instructions.png
var images embed.FS

func Read(name string) ([]byte, error) { return images.ReadFile(name + ".png") }
