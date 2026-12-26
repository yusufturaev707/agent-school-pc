//go:build !windows

package icons

import "image"

func extract(string, int) (*image.NRGBA, error) { return nil, ErrUnsupported }
