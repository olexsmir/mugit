package config

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

func unmarshal(in []byte, out any) error {
	if out == nil {
		return errors.New("out must be a non-nil pointer to struct")
	}

	rv := reflect.ValueOf(out)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return errors.New("out must be a non-nil pointer to struct")
	}

	fields, err := collectFields(rv.Elem())
	if err != nil {
		return err
	}

	for _, spec := range fields {
		if spec.defaultTrue {
			spec.val.SetBool(true)
		}
	}

	seen := make(map[string]bool, len(fields))
	lines := strings.SplitSeq(string(in), "\n")
	lineNum := 0
	for rawLine := range lines {
		lineNum++
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		rawKey, rawVal, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("line %d: missing '='", lineNum)
		}

		key := strings.TrimSpace(rawKey)
		if key == "" {
			return fmt.Errorf("line %d: empty key", lineNum)
		}

		spec, ok := fields[key]
		if !ok {
			return fmt.Errorf("line %d: unknown key %q", lineNum, key)
		}
		if seen[key] && !spec.repeatable {
			return fmt.Errorf("line %d: duplicate key %q", lineNum, key)
		}
		seen[key] = true

		if err := assignField(spec.val, rawVal); err != nil {
			return fmt.Errorf("line %d (%s): %w", lineNum, key, err)
		}
	}

	return nil
}

type fieldSpec struct {
	val         reflect.Value
	repeatable  bool
	defaultTrue bool
}

func collectFields(sv reflect.Value) (map[string]fieldSpec, error) {
	st := sv.Type()
	nf := st.NumField()
	fields := make(map[string]fieldSpec, nf)
	for i := range nf {
		sf := st.Field(i)
		tag, ok := sf.Tag.Lookup("c")
		if !ok || tag == "-" {
			continue
		}

		name, opts, hasOpts := strings.Cut(tag, ",")
		if name == "" {
			return nil, fmt.Errorf("field %s: empty conf tag name", sf.Name)
		}
		if _, ok := fields[name]; ok {
			return nil, fmt.Errorf("field %s: duplicate conf tag %q", sf.Name, name)
		}

		fv := sv.Field(i)
		repeatable, defaultTrue := false, false
		if hasOpts {
			for opt := range strings.SplitSeq(opts, ",") {
				switch opt {
				case "rep":
					if fv.Kind() != reflect.Slice {
						return nil, fmt.Errorf("field %s: repeatable option requires slice type", sf.Name)
					}
					repeatable = true
				case "true":
					if fv.Kind() != reflect.Bool {
						return nil, fmt.Errorf("field %s: true option requires bool type", sf.Name)
					}
					defaultTrue = true
				default:
					return nil, fmt.Errorf("field %s: unknown conf tag option %q", sf.Name, opt)
				}
			}
		}

		fields[name] = fieldSpec{
			val:         fv,
			repeatable:  repeatable,
			defaultTrue: defaultTrue,
		}
	}
	return fields, nil
}

func assignField(dst reflect.Value, rawVal string) error {
	if dst.Kind() == reflect.Slice {
		items, err := parseTokens(rawVal, true)
		if err != nil {
			return err
		}
		elemType := dst.Type().Elem()
		for _, item := range items {
			elem := reflect.New(elemType).Elem()
			if err := setScalar(elem, item); err != nil {
				return err
			}
			dst.Set(reflect.Append(dst, elem))
		}
		return nil
	}

	vals, err := parseTokens(rawVal, false)
	if err != nil {
		return err
	}
	return setScalar(dst, vals[0])
}

func setScalar(dst reflect.Value, raw string) error {
	if dst.Type() == reflect.TypeFor[time.Duration]() {
		d, err := time.ParseDuration(raw)
		if err != nil {
			return err
		}
		dst.SetInt(int64(d))
		return nil
	}

	switch dst.Kind() {
	case reflect.String:
		dst.SetString(raw)
		return nil

	case reflect.Bool:
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return err
		}
		dst.SetBool(b)
		return nil

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(raw, 10, dst.Type().Bits())
		if err != nil {
			return err
		}
		dst.SetInt(n)
		return nil

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(raw, 10, dst.Type().Bits())
		if err != nil {
			return err
		}
		dst.SetUint(n)
		return nil

	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(raw, dst.Type().Bits())
		if err != nil {
			return err
		}
		dst.SetFloat(f)
		return nil

	default:
		return fmt.Errorf("unsupported field type %s", dst.Type())
	}
}

func parseTokens(raw string, allowComma bool) ([]string, error) {
	i := skipSpaces(raw, 0)
	if i >= len(raw) || raw[i] == '#' {
		if allowComma {
			return nil, nil
		}
		return []string{""}, nil
	}

	var items []string
	for i < len(raw) {
		i = skipSpaces(raw, i)
		if i >= len(raw) || raw[i] == '#' {
			break
		}
		if raw[i] == '"' || raw[i] == '\'' {
			val, consumed, err := scanQuoted(raw[i:])
			if err != nil {
				return nil, err
			}
			i += consumed
			i = skipSpaces(raw, i)

			switch {
			case i >= len(raw) || raw[i] == '#':
				items = append(items, val)
				return items, nil
			case allowComma && raw[i] == ',':
				items = append(items, val)
				i++
			default:
				return nil, fmt.Errorf("unexpected character %q after closing quote", raw[i])
			}
			continue
		}

		val, next, stoppedAtComment := scanUnquoted(raw, i, allowComma)
		if val != "" || !allowComma {
			items = append(items, val)
		}
		i = next
		if stoppedAtComment || i >= len(raw) {
			break
		}
		if allowComma && raw[i] == ',' {
			i++
		}
	}

	if !allowComma && len(items) == 0 {
		return []string{""}, nil
	}
	return items, nil
}

func scanQuoted(s string) (string, int, error) {
	quote := s[0]
	var b strings.Builder

	for i := 1; i < len(s); i++ {
		ch := s[i]
		if ch == quote {
			return b.String(), i + 1, nil
		}
		if quote == '\'' {
			if ch == '\\' && i+1 < len(s) && (s[i+1] == '\\' || s[i+1] == '\'') {
				i++
				b.WriteByte(s[i])
				continue
			}
			b.WriteByte(ch)
			continue
		}
		if ch == '\\' {
			i++
			if i >= len(s) {
				return "", 0, errors.New("unterminated escape sequence")
			}
			switch s[i] {
			case '\\', '"':
				b.WriteByte(s[i])
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			default:
				return "", 0, fmt.Errorf("invalid escape sequence \\%c", s[i])
			}
			continue
		}
		b.WriteByte(ch)
	}

	return "", 0, errors.New("unterminated quote")
}

func scanUnquoted(s string, start int, allowComma bool) (val string, next int, stoppedAtComment bool) {
	end := len(s)
	for i := start; i < len(s); i++ {
		if allowComma && s[i] == ',' {
			return strings.TrimRight(s[start:i], " \t"), i, false
		}
		if s[i] == '#' && (i == start || s[i-1] == ' ' || s[i-1] == '\t') {
			return strings.TrimRight(s[start:i], " \t"), i, true
		}
	}
	return strings.TrimRight(s[start:end], " \t"), end, false
}

func skipSpaces(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}
