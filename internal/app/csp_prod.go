//go:build !dev

package app

func cspForBuild() string { return ContentSecurityPolicy }
