package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// colorBlack is black in every variant. Icons are coloured by name
// (theme.NewColoredResource), and the theme has no name that is black in
// both light and dark mode; the red band of a very urgent todo needs one.
const colorBlack fyne.ThemeColorName = "todocalendar.black"

// appTheme is Fyne's default theme plus colorBlack, and with a readable grey
// for labels of low importance. They take the colour of disabled things,
// which Fyne makes almost the same as the background.
type appTheme struct{ fyne.Theme }

func newAppTheme() fyne.Theme { return appTheme{theme.DefaultTheme()} }

func (t appTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	if n == colorBlack {
		return color.Black
	}
	if n == theme.ColorNameDisabled {
		n = theme.ColorNamePlaceHolder
	}
	return t.Theme.Color(n, v)
}

// textColor is the app's theme with another text colour, for one widget:
// a label takes its colour from the theme only.
type textColor struct {
	fyne.Theme
	c color.Color
}

func (t textColor) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	if n == theme.ColorNameForeground {
		return t.c
	}
	return t.Theme.Color(n, v)
}
