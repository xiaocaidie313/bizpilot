package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListImports(c *gin.Context) {
	result, err := h.service.ListImports(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) GetImport(c *gin.Context) {
	id, e := paramID(c, "import_id")
	if e != nil {
		fail(c, e)
		return
	}
	result, err := h.service.GetImport(c.Request.Context(), shopID(c), id)
	send(c, result, err)
}

func (h *Handler) GetExport(c *gin.Context) {
	id, e := paramID(c, "export_id")
	if e != nil {
		fail(c, e)
		return
	}
	result, err := h.service.GetExport(c.Request.Context(), shopID(c), id)
	send(c, result, err)
}

func (h *Handler) ImportErrors(c *gin.Context) {
	id, e := paramID(c, "import_id")
	if e != nil {
		fail(c, e)
		return
	}
	result, err := h.service.ImportErrors(c.Request.Context(), shopID(c), id, types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) CreateExport(c *gin.Context) {
	writeBody[types.ExportInput](c, 202, func(in types.ExportInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateExport(c.Request.Context(), shopID(c), in, m)
	})
}
