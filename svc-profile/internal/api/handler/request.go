package handler

import (
	"encoding/json"
	"net/http"
)

func BindJSON(w http.ResponseWriter, r *http.Request, dst any, validate *RequestValidator) error {
	if r.ContentLength > validate.maxBodyBytes {
		return &http.MaxBytesError{Limit: validate.maxBodyBytes}
	}

	r.Body = http.MaxBytesReader(w, r.Body, validate.maxBodyBytes)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return err
	}

	return validate.Struct(dst)
}
