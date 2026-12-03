package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

// Validator is the behavior required by JSON binding.
type Validator interface {
	Struct(any) error
}

func NewValidator() *validator.Validate {
	v := validator.New()
	v.SetTagName("binding")
	v.RegisterTagNameFunc(func(field reflect.StructField) string {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		return name
	})
	return v
}

// BindJSON reads one JSON object into a request struct and validates its binding tags.
// On failure it sends the public response. The handler must return immediately.
func BindJSON[T any](c *gin.Context, dst *T, requestValidator Validator) bool {
	var body json.RawMessage
	decoder := json.NewDecoder(c.Request.Body)
	if err := decoder.Decode(&body); err != nil || body[0] != '{' || decoder.Decode(new(json.RawMessage)) != io.EOF {
		Fail(c, ValidationError, ErrorDetail{Field: "body", Issue: "请提交一个有效的 JSON 对象"})
		return false
	}
	var input T
	if err := json.Unmarshal(body, &input); err != nil {
		field := "body"
		var mismatch *json.UnmarshalTypeError
		if errors.As(err, &mismatch) && mismatch.Offset > 0 {
			tokens := json.NewDecoder(bytes.NewReader(body))
			tokens.UseNumber()
			if path := jsonFieldAt(tokens, mismatch.Offset, ""); path != "" {
				field = path
			}
		}
		Fail(c, ValidationError, ErrorDetail{Field: field, Issue: "字段类型或格式不正确"})
		return false
	}
	if err := requestValidator.Struct(input); err != nil {
		var fields validator.ValidationErrors
		if !errors.As(err, &fields) {
			Fail(c, InternalError)
			return false
		}
		details := make([]ErrorDetail, 0, len(fields))
		for _, field := range fields {
			path := strings.TrimPrefix(field.Namespace(), reflect.TypeOf(input).Name()+".")
			issue := "字段值无效"
			switch field.Tag() {
			case "required":
				issue = "此项必填"
			case "gte", "min":
				issue = "低于允许的最小值 " + field.Param()
			case "lte", "max":
				issue = "超过允许的最大值 " + field.Param()
			case "oneof":
				issue = "请选择允许的值"
			}
			details = append(details, ErrorDetail{Field: path, Issue: issue})
		}
		Fail(c, ValidationError, details...)
		return false
	}
	*dst = input
	return true
}

// UnmarshalTypeError.Field omits array indices. Walk the already validated JSON
// up to the failing token so the client can locate the exact form input.
func jsonFieldAt(decoder *json.Decoder, offset int64, path string) string {
	token, _ := decoder.Token()
	if decoder.InputOffset() >= offset {
		if path == "" {
			return "body"
		}
		return path
	}
	switch token {
	case json.Delim('{'):
		for decoder.More() {
			key, _ := decoder.Token()
			name := key.(string)
			if path != "" {
				name = path + "." + name
			}
			if found := jsonFieldAt(decoder, offset, name); found != "" {
				return found
			}
		}
		_, _ = decoder.Token()
	case json.Delim('['):
		for i := 0; decoder.More(); i++ {
			if found := jsonFieldAt(decoder, offset, path+"["+strconv.Itoa(i)+"]"); found != "" {
				return found
			}
		}
		_, _ = decoder.Token()
	}
	return ""
}
