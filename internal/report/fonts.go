package report

import _ "embed"

//go:embed fonts/NotoSans-Regular.ttf
var regularFont []byte

//go:embed fonts/NotoSans-Bold.ttf
var boldFont []byte

//go:embed fonts/LICENSE.txt
var fontLicense string

func FontLicense() string {
	return fontLicense
}
