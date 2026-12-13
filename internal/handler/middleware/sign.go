package middleware

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
)

type MiddlewareSign struct {
	key string
}

func NewMiddlewareSign(key string) *MiddlewareSign {

	return &MiddlewareSign{key: key}
}

// WithSignCheck проверка подписи тела запроса
func (m *MiddlewareSign) WithSign(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hash := r.Header.Get("HashSHA256")
		fmt.Println(hash)
		if m.key == "" || hash == "" {
			next.ServeHTTP(w, r)
			return
		}
		defer r.Body.Close()
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "cannot read request body", http.StatusBadRequest)
			return
		}
		ok, err := checkSign(body, m.key, hash)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(fmt.Sprintf("check sign error: %s", err)))
			return
		}
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte("incorrect sign"))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))

		ws := NewWriterWithSign(w)
		next.ServeHTTP(ws, r)

		// Если статус не был установлен раньше, используем 200.
		if ws.statusCode == 0 {
			ws.statusCode = http.StatusOK
		}

		// Вычисляем подпись ответа.
		responseBody := ws.body.Bytes()
		responseHash := getSign(responseBody, m.key)

		w.Header().Set("HashSHA256", responseHash)

		// Отправляем ответ с сохранением статуса.
		w.WriteHeader(ws.statusCode)
		_, _ = w.Write(responseBody)
	})
}

// WriterWithSign структура для подмены writer для логирования
type WriterWithSign struct {
	w          http.ResponseWriter
	body       bytes.Buffer
	statusCode int
}

func NewWriterWithSign(w http.ResponseWriter) *WriterWithSign {
	return &WriterWithSign{w: w}
}

func (ws *WriterWithSign) WriteHeader(statusCode int) {
	if ws.statusCode != 0 {
		return
	}
	ws.statusCode = statusCode
}

func (ws *WriterWithSign) Write(p []byte) (int, error) {
	if ws.statusCode == 0 {
		ws.statusCode = http.StatusOK
	}
	return ws.body.Write(p)
}

func (ws *WriterWithSign) Header() http.Header {
	return ws.w.Header()
}

// checkSign проверка подписи
func checkSign(data []byte, secretKey, hashSrc string) (bool, error) {
	h := hmac.New(sha256.New, []byte(secretKey))
	_, err := h.Write(data)
	if err != nil {
		return false, err
	}
	hashSrcB, err := hex.DecodeString(hashSrc)
	if err != nil {
		return false, err
	}
	return hmac.Equal(h.Sum(nil), hashSrcB), nil
}

// getSign создание подписи
func getSign(data []byte, secretKey string) string {
	h := hmac.New(sha256.New, []byte(secretKey))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}
