package server

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"
)

const publicIconsURL = "https://www.iconaut.xyz"

// envLinkIcons reads CANVAS_LINK_ICONS: false (default), true for the public iconaut, or the URL of your own.
func envLinkIcons() (string, error) {
	v := strings.TrimSpace(os.Getenv("CANVAS_LINK_ICONS"))
	if v == "" {
		return "", nil
	}
	if on, err := strconv.ParseBool(v); err == nil {
		if on {
			return publicIconsURL, nil
		}
		return "", nil
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("CANVAS_LINK_ICONS must be true, false or the base URL of an iconaut server such as https://icons.example.com")
	}
	return strings.TrimRight(v, "/"), nil
}

func (s *Server) canvasSettings(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"link_icons_url": s.linkIconsURL})
}
