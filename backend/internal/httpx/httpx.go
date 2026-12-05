// Package httpx tem utilitários pequenos de JSON e erros HTTP.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

func NewError(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}

var (
	ErrUnauthorized = NewError(http.StatusUnauthorized, "unauthorized", "autenticação necessária")
	ErrForbidden    = NewError(http.StatusForbidden, "forbidden", "sem permissão")
	ErrNotFound     = NewError(http.StatusNotFound, "not_found", "não encontrado")
)

func BadRequest(msg string) *Error { return NewError(http.StatusBadRequest, "bad_request", msg) }
func Conflict(msg string) *Error   { return NewError(http.StatusConflict, "conflict", msg) }

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// WriteError escreve um *Error ou um 500 genérico.
func WriteError(w http.ResponseWriter, err error) {
	var e *Error
	if errors.As(err, &e) {
		JSON(w, e.Status, e)
		return
	}
	JSON(w, http.StatusInternalServerError, NewError(500, "internal", "erro interno"))
}

// Decode lê JSON do corpo com limite de 1 MiB e recusa campos desconhecidos.
func Decode(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return BadRequest("JSON inválido: " + err.Error())
	}
	return nil
}

// Handler adapta funções que devolvem erro.
type Handler func(w http.ResponseWriter, r *http.Request) error

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := h(w, r); err != nil {
		WriteError(w, err)
	}
}
