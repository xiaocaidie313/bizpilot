package handler

import (
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"strconv"
)

// Handler 只处理 HTTP 参数、响应和中间件；所有用例交给 service。
type Handler struct{ service *service.Service }

func New(s *service.Service) *Handler { return &Handler{service: s} }
func bad(message string) error        { return types.Invalid(message) }
func fail(c *gin.Context, err error) {
	var e *types.BusinessError
	if !errors.As(err, &e) {
		_ = c.Error(err)
		e = &types.BusinessError{Status: 500, Code: "INTERNAL_ERROR", Message: "服务处理失败"}
	}
	c.AbortWithStatusJSON(e.Status, gin.H{"error": gin.H{"code": e.Code, "message": e.Message, "request_id": c.GetString("request_id")}})
}
func send(c *gin.Context, result types.Response, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, result)
}
func mutation(c *gin.Context, status int) types.Mutation {
	return types.Mutation{Key: c.GetHeader("Idempotency-Key"), Scope: c.Request.Method + ":" + c.Request.URL.Path, Path: c.Request.URL.Path, RequestHash: c.GetString("request_hash"), Status: status}
}
func sendMutation(c *gin.Context, result types.MutationResult, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	if result.Location != "" {
		c.Header("Location", result.Location)
	}
	c.Data(result.Status, "application/json; charset=utf-8", result.Payload)
}
func writeBody[T any](c *gin.Context, status int, operation func(T, types.Mutation) (types.MutationResult, error)) {
	var in T
	if err := bind(c, &in); err != nil {
		fail(c, err)
		return
	}
	result, err := operation(in, mutation(c, status))
	sendMutation(c, result, err)
}
func shopID(c *gin.Context) uint { return c.GetUint("shop_id") }
func bind(c *gin.Context, v any) error {
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return bad("请求体过大或读取失败")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(v); err != nil {
		return bad("JSON 字段格式错误或包含未支持字段")
	}
	if err = dec.Decode(new(any)); err != io.EOF {
		return bad("请求体只能包含一个 JSON 对象")
	}
	var canonical any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	_ = d.Decode(&canonical)
	normalized, _ := json.Marshal(canonical)
	sum := sha256.Sum256(normalized)
	c.Set("request_hash", hex.EncodeToString(sum[:]))
	return nil
}
func paramID(c *gin.Context, name string) (uint, error) {
	n, err := strconv.ParseUint(c.Param(name), 10, 63)
	if err != nil || n == 0 {
		return 0, bad(name + " 必须是正整数")
	}
	return uint(n), nil
}
func requestContext(c *gin.Context) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		fail(c, e)
		return
	}
	id := hex.EncodeToString(b[:])
	c.Set("request_id", id)
	c.Header("X-Request-ID", id)
	c.Header("X-BizPilot-Mode", "fixed-test-identity")
	c.Header("Access-Control-Allow-Origin", "*")
	c.Header("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key")
	c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	c.Header("Access-Control-Expose-Headers", "Location, X-Request-ID, X-BizPilot-Mode")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 6<<20)
	if c.Request.Method == "OPTIONS" {
		c.AbortWithStatus(204)
		return
	}
	c.Next()
}
func (h *Handler) ShopScope(c *gin.Context) {
	id, e := paramID(c, "shop_id")
	if e != nil {
		fail(c, e)
		return
	}
	if e = h.service.CheckShop(c.Request.Context(), id); e != nil {
		fail(c, e)
		return
	}
	c.Set("shop_id", id)
	c.Next()
}
