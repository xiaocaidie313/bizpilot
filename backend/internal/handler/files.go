package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/gin-gonic/gin"
	"io"
)

func (h *Handler) CreateImport(c *gin.Context) {
	resource := c.PostForm("resource")
	file, e := c.FormFile("file")
	if e != nil {
		fail(c, bad("需要 multipart/form-data 的 resource 和 file"))
		return
	}
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}
	stream, e := file.Open()
	if e != nil {
		fail(c, e)
		return
	}
	defer stream.Close()
	payload, e := io.ReadAll(io.LimitReader(stream, (5<<20)+1))
	if e != nil || len(payload) > 5<<20 {
		fail(c, bad("CSV 文件不能超过 5 MiB"))
		return
	}
	sum := sha256.Sum256(append([]byte(resource+"\x00"), payload...))
	c.Set("request_hash", hex.EncodeToString(sum[:]))
	result, e := h.service.CreateImport(c.Request.Context(), shopID(c), resource, payload, mutation(c, 202))
	sendMutation(c, result, e)
}
func (h *Handler) ExportFile(c *gin.Context) {
	id, e := paramID(c, "export_id")
	if e != nil {
		fail(c, e)
		return
	}
	task, e := h.service.ExportFile(c.Request.Context(), shopID(c), id)
	if e != nil {
		fail(c, e)
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s-%d.csv", task.Resource, task.ID))
	c.Data(200, "text/csv; charset=utf-8", task.Result)
}
