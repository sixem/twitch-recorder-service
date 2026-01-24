// Time formatting helpers for template tokens.
package template

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const defaultTimeFormat = "20060102-150405"

func formatTemplateTime(value time.Time, format string) (string, error) {
	if value.IsZero() {
		return "", nil
	}
	if format == "" {
		format = defaultTimeFormat
	}
	value = value.In(time.Local)
	if strings.Contains(format, "%") {
		return formatStrftime(value, format)
	}
	return value.Format(format), nil
}

func formatStrftime(value time.Time, format string) (string, error) {
	var out strings.Builder
	out.Grow(len(format))

	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			out.WriteByte(format[i])
			continue
		}
		if i+1 >= len(format) {
			return "", fmt.Errorf("dangling %% in time format")
		}
		i++
		switch format[i] {
		case '%':
			out.WriteByte('%')
		case 'Y':
			out.WriteString(value.Format("2006"))
		case 'y':
			out.WriteString(value.Format("06"))
		case 'm':
			out.WriteString(value.Format("01"))
		case 'd':
			out.WriteString(value.Format("02"))
		case 'H':
			out.WriteString(value.Format("15"))
		case 'I':
			out.WriteString(value.Format("03"))
		case 'M':
			out.WriteString(value.Format("04"))
		case 'S':
			out.WriteString(value.Format("05"))
		case 'f':
			out.WriteString(fmt.Sprintf("%06d", value.Nanosecond()/1000))
		case 'L':
			out.WriteString(fmt.Sprintf("%03d", value.Nanosecond()/1e6))
		case 'z':
			out.WriteString(value.Format("-0700"))
		case 'Z':
			out.WriteString(value.Format("MST"))
		case 'a':
			out.WriteString(value.Format("Mon"))
		case 'A':
			out.WriteString(value.Format("Monday"))
		case 'b':
			out.WriteString(value.Format("Jan"))
		case 'B':
			out.WriteString(value.Format("January"))
		case 'j':
			out.WriteString(value.Format("002"))
		case 'p':
			out.WriteString(value.Format("PM"))
		case 's':
			out.WriteString(strconv.FormatInt(value.Unix(), 10))
		case 'T':
			out.WriteString(value.Format("15:04:05"))
		case 'F':
			out.WriteString(value.Format("2006-01-02"))
		case 'R':
			out.WriteString(value.Format("15:04"))
		case 'D':
			out.WriteString(value.Format("01/02/06"))
		default:
			return "", fmt.Errorf("unsupported strftime directive %%%c", format[i])
		}
	}

	return out.String(), nil
}
