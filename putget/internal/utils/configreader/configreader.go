// Package configreader reads config from tags, JSON, env, flags.
package configreader

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var durationType = reflect.TypeFor[time.Duration]()

// ReadConfig loads config.
// DEFAULT (struct tags) -> JSON -> ENV -> FLAG
// NB: only some data types are supported.
func ReadConfig(
	cfg any,
	prefix string,
	args []string,
	jsonPath string,
	jsonEnKey string,
	applyCustomFlags func(fs *flag.FlagSet),
) error {

	var err error

	v := reflect.ValueOf(cfg)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return 		errors.New("bad cfg: want non-nil struct pointer")
	}

	err = applyTagDefaults(v.Elem())
	if err != nil {
		return err
	}

	if jsonPath != "" {
		err = applyJSONConfig(cfg, jsonPath, jsonEnKey)
		if err != nil {
			return err
		}
	}

	err = applyEnvConfig(v.Elem(), prefix)
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("configreader", flag.ContinueOnError)
	applyCLIFlags(v.Elem(), "", fs)
	if applyCustomFlags != nil {
		applyCustomFlags(fs)
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	return nil
}

func applyJSONConfig(cfg any, path string, enKey string) error {
	if path == "" {
		return nil
	}
	bytes, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading json config %q: %w", path, err)
	}
	bytes, err = decrypt(bytes, enKey)
	if err != nil {
		return fmt.Errorf("decrypting json config %q: %w", path, err)
	}
	if err := json.Unmarshal(bytes, cfg); err != nil {
		return fmt.Errorf("parsing json config %q: %w", path, err)
	}
	return nil
}

func applyTagDefaults(v reflect.Value) error {
	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		if !field.CanSet() {
			continue
		}
		fieldType := t.Field(i)
		if field.Kind() == reflect.Struct && field.Type() != durationType {
			err := applyTagDefaults(field)
			if err != nil {
				return err
			}
			continue
		}
		defaultValue := fieldType.Tag.Get("default")
		if defaultValue == "" {
			continue
		}
		err := setValue(field, defaultValue, fieldType.Name)
		if err != nil {
			return err
		}
	}
	return nil
}

func applyEnvConfig(v reflect.Value, prefix string) error {
	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		if !field.CanSet() {
			continue
		}
		fieldType := t.Field(i)
		fieldName := fieldType.Name
		envName := fieldType.Tag.Get("env")
		if envName == "" {
			envName = camelToSnake(fieldName, "_", true)
		}
		if prefix != "" {
			envName = strings.ToUpper(prefix + "_" + envName)
		}
		if field.Kind() == reflect.Struct && field.Type() != durationType {
			err := applyEnvConfig(field, envName)
			if err != nil {
				return err
			}
			continue
		}
		if envVal, exists := getEnvValue(envName); exists {
			err := setValue(field, envVal, envName)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func applyCLIFlags(v reflect.Value, prefix string, fs *flag.FlagSet) {
	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		if !field.CanSet() {
			continue
		}
		fieldType := t.Field(i)
		fieldName := fieldType.Name
		flagName := fieldType.Tag.Get("flag")
		if flagName == "" {
			flagName = camelToSnake(fieldName, "-", false)
		}
		if prefix != "" {
			flagName = prefix + "-" + flagName
		}
		flagName = strings.ToLower(flagName)

		if field.Kind() == reflect.Struct && field.Type() != durationType {
			applyCLIFlags(field, flagName, fs)
			continue
		}
		flagUsage := fieldType.Tag.Get("usage")
		flagValue := field.Interface()

		switch field.Kind() {
		case reflect.String:
			if ptr, ok := reflect.TypeAssert[*string](field.Addr()); ok {
				defaultValue, _ := flagValue.(string)
				fs.StringVar(ptr, flagName, defaultValue, flagUsage)
			}
		case reflect.Int:
			if ptr, ok := reflect.TypeAssert[*int](field.Addr()); ok {
				defaultValue, _ := flagValue.(int)
				fs.IntVar(ptr, flagName, defaultValue, flagUsage)
			}
		case reflect.Uint:
			if ptr, ok := reflect.TypeAssert[*uint](field.Addr()); ok {
				defaultValue, _ := flagValue.(uint)
				fs.UintVar(ptr, flagName, defaultValue, flagUsage)
			}
		case reflect.Int64:
			if field.Type() == durationType {
				if ptr, ok := reflect.TypeAssert[*time.Duration](field.Addr()); ok {
					defaultValue, _ := flagValue.(time.Duration)
					fs.DurationVar(ptr, flagName, defaultValue, flagUsage)
				}
			} else {
				if ptr, ok := reflect.TypeAssert[*int64](field.Addr()); ok {
					defaultValue, _ := flagValue.(int64)
					fs.Int64Var(ptr, flagName, defaultValue, flagUsage)
				}
			}
		case reflect.Uint64:
			if ptr, ok := reflect.TypeAssert[*uint64](field.Addr()); ok {
				defaultValue, _ := flagValue.(uint64)
				fs.Uint64Var(ptr, flagName, defaultValue, flagUsage)
			}
		case reflect.Float64:
			if ptr, ok := reflect.TypeAssert[*float64](field.Addr()); ok {
				defaultValue, _ := flagValue.(float64)
				fs.Float64Var(ptr, flagName, defaultValue, flagUsage)
			}
		case reflect.Bool:
			if ptr, ok := reflect.TypeAssert[*bool](field.Addr()); ok {
				defaultValue, _ := flagValue.(bool)
				fs.BoolVar(ptr, flagName, defaultValue, flagUsage)
			}
		case reflect.Slice:
			fs.Func(flagName, flagUsage, func(s string) error {
				return setSliceValue(field, s, fieldName)
			})
		default:
			continue
		}
	}
}

func setValue(field reflect.Value, value string, fieldName string) error {

	switch field.Kind() {
	case reflect.String:
		field.SetString(value)
	case reflect.Int:
		v, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("field %q: %w", fieldName, err)
		}
		field.SetInt(int64(v))
	case reflect.Int64:
		if field.Type() == durationType {
			d, err := time.ParseDuration(value)
			if err != nil {
				return fmt.Errorf("field %q: %w", fieldName, err)
			}
			field.SetInt(int64(d))
		} else {
			v, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return fmt.Errorf("field %q: %w", fieldName, err)
			}
			field.SetInt(v)
		}
	case reflect.Uint:
		v, err := strconv.ParseUint(value, 10, strconv.IntSize)
		if err != nil {
			return fmt.Errorf("field %q: %w", fieldName, err)
		}
		field.SetUint(v)
	case reflect.Uint64:
		v, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return fmt.Errorf("field %q: %w", fieldName, err)
		}
		field.SetUint(v)
	case reflect.Float64:
		v, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return fmt.Errorf("field %q: %w", fieldName, err)
		}
		field.SetFloat(v)
	case reflect.Bool:
		v, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("field %q: %w", fieldName, err)
		}
		field.SetBool(v)
	case reflect.Slice:
		return setSliceValue(field, value, fieldName)
	default:
		return fmt.Errorf("unsupported type %s for field %q", field.Type(), fieldName)
	}
	return nil
}

func setSliceValue(field reflect.Value, value string, fieldName string) error {
	elemType := field.Type().Elem()
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		if elemType.Kind() == reflect.Uint8 {
			field.SetBytes([]byte{})
			return nil
		}
		field.Set(reflect.MakeSlice(field.Type(), 0, 0))
		return nil
	}

	// read bytes from base64-encoded string
	if elemType.Kind() == reflect.Uint8 {
		v := anyB64(trimmed)
		decoded, err := base64.RawURLEncoding.DecodeString(v)
		if err != nil {
			return fmt.Errorf("invalid base64 for field %q: %w", fieldName, err)
		}
		field.SetBytes(decoded)
		return nil
	}

	// read slice[struct] from json-string as [{}, {}, ...]
	if elemType.Kind() == reflect.Struct {
		data := []byte(trimmed)
		elemPtr := reflect.New(field.Type())
		err := json.Unmarshal(data, elemPtr.Interface())
		if err != nil {
			return fmt.Errorf("invalid json for field %q: %w", fieldName, err)
		}
		field.Set(elemPtr.Elem())
		return nil
	}

	// check if the slice is of a basic type (string, int, uint, int64, uint64, float64)
	switch elemType.Kind() {
	case reflect.String, reflect.Int, reflect.Uint, reflect.Int64, reflect.Uint64, reflect.Float64:
	default:
		return fmt.Errorf("unsupported slice element type %s for field %q", elemType, fieldName)
	}

	// read slice of basic types from comma-separated string
	parts := strings.Split(trimmed, ",")
	slice := reflect.MakeSlice(field.Type(), len(parts), len(parts))

	for i, part := range parts {
		item := strings.TrimSpace(part)
		elem := slice.Index(i)

		switch elemType.Kind() {
		case reflect.String:
			elem.SetString(item)
		case reflect.Int:
			v, err := strconv.Atoi(item)
			if err != nil {
				return fmt.Errorf("field %q at index %d: %w", fieldName, i, err)
			}
			elem.SetInt(int64(v))
		case reflect.Uint:
			v, err := strconv.ParseUint(item, 10, strconv.IntSize)
			if err != nil {
				return fmt.Errorf("field %q at index %d: %w", fieldName, i, err)
			}
			elem.SetUint(v)
		case reflect.Int64:
			v, err := strconv.ParseInt(item, 10, 64)
			if err != nil {
				return fmt.Errorf("field %q at index %d: %w", fieldName, i, err)
			}
			elem.SetInt(v)
		case reflect.Uint64:
			v, err := strconv.ParseUint(item, 10, 64)
			if err != nil {
				return fmt.Errorf("field %q at index %d: %w", fieldName, i, err)
			}
			elem.SetUint(v)
		case reflect.Float64:
			v, err := strconv.ParseFloat(item, 64)
			if err != nil {
				return fmt.Errorf("field %q at index %d: %w", fieldName, i, err)
			}
			elem.SetFloat(v)
		default:
			return fmt.Errorf("unsupported slice element type %s for field %q", elemType, fieldName)
		}
	}
	field.Set(slice)
	return nil
}

func getEnvValue(envName string) (string, bool) {
	// NB: «To distinguish between an empty value and an unset value, use LookupEnv»
	if envName == "" {
		return "", false
	}
	_, ok := os.LookupEnv(envName)
	if !ok {
		return "", false
	}
	return os.Getenv(envName), true
}

func camelToSnake(input string, separator string, upper bool) string {
	var builder strings.Builder
	runes := []rune(input)
	for i, r := range runes {
		if unicode.IsUpper(r) {
			if i > 0 {
				prev := runes[i-1]
				nextIsLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
				if unicode.IsLower(prev) || (unicode.IsUpper(prev) && nextIsLower) {
					builder.WriteString(separator)
				}
			}
			builder.WriteRune(unicode.ToLower(r))
			continue
		}
		builder.WriteRune(r)
	}
	result := builder.String()
	if upper {
		result = strings.ToUpper(result)
	}
	return result
}

func anyB64(s string) string {
	s = strings.ReplaceAll(s, "+", "-")
	s = strings.ReplaceAll(s, "/", "_")
	s = strings.TrimRight(s, "=")
	return s
}

func decrypt(data []byte, key string) ([]byte, error) {
	if key == "" {
		return data, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(anyB64(strings.TrimSpace(string(data))))
	if err != nil {
		return nil, fmt.Errorf("decoding base64 ciphertext: %w", err)
	}
	keyHash := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(keyHash[:])
	if err != nil {
		return nil, fmt.Errorf("cipher init: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("gcm init: %w", err)
	}
	nonceSize := gcm.NonceSize()
	if len(decoded) < nonceSize {
		return nil, errors.New("invalid ciphertext: too short")
	}
	nonce, ciphertext := decoded[:nonceSize], decoded[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("decrypting data: %w", err)
	}
	return plaintext, nil
}
