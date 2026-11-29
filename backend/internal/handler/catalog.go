package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListShops(c *gin.Context) {
	result, err := h.service.ListShops(c.Request.Context(), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) CreateShop(c *gin.Context) {
	writeBody[types.ShopInput](c, 201, func(in types.ShopInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateShop(c.Request.Context(), in, m)
	})
}

func (h *Handler) GetShop(c *gin.Context) {
	result, err := h.service.GetShop(c.Request.Context(), shopID(c))
	send(c, result, err)
}

func (h *Handler) PatchShop(c *gin.Context) {
	writeBody[types.ShopPatch](c, 200, func(in types.ShopPatch, m types.Mutation) (types.MutationResult, error) {
		return h.service.PatchShop(c.Request.Context(), shopID(c), in, m)
	})
}

func (h *Handler) ListProducts(c *gin.Context) {
	result, err := h.service.ListProducts(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) CreateProduct(c *gin.Context) {
	writeBody[types.ProductInput](c, 201, func(in types.ProductInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateProduct(c.Request.Context(), shopID(c), in, m)
	})
}

func (h *Handler) GetProduct(c *gin.Context) {
	id, e := paramID(c, "product_id")
	if e != nil {
		fail(c, e)
		return
	}
	result, err := h.service.GetProduct(c.Request.Context(), shopID(c), id)
	send(c, result, err)
}

func (h *Handler) PatchProduct(c *gin.Context) {
	id, e := paramID(c, "product_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody[types.ProductPatch](c, 200, func(in types.ProductPatch, m types.Mutation) (types.MutationResult, error) {
		return h.service.PatchProduct(c.Request.Context(), shopID(c), id, in, m)
	})
}

func (h *Handler) DeleteProduct(c *gin.Context) {
	id, e := paramID(c, "product_id")
	if e != nil {
		fail(c, e)
		return
	}
	if e = h.service.DeleteProduct(c.Request.Context(), shopID(c), id); e != nil {
		fail(c, e)
		return
	}
	c.Status(204)
}

func (h *Handler) ListCustomers(c *gin.Context) {
	result, err := h.service.ListCustomers(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) CreateCustomer(c *gin.Context) {
	writeBody[types.CustomerInput](c, 201, func(in types.CustomerInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateCustomer(c.Request.Context(), shopID(c), in, m)
	})
}

func (h *Handler) GetCustomer(c *gin.Context) {
	id, e := paramID(c, "customer_id")
	if e != nil {
		fail(c, e)
		return
	}
	result, err := h.service.GetCustomer(c.Request.Context(), shopID(c), id)
	send(c, result, err)
}

func (h *Handler) PatchCustomer(c *gin.Context) {
	id, e := paramID(c, "customer_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody[types.CustomerPatch](c, 200, func(in types.CustomerPatch, m types.Mutation) (types.MutationResult, error) {
		return h.service.PatchCustomer(c.Request.Context(), shopID(c), id, in, m)
	})
}

func (h *Handler) DeleteCustomer(c *gin.Context) {
	id, e := paramID(c, "customer_id")
	if e != nil {
		fail(c, e)
		return
	}
	if e = h.service.DeleteCustomer(c.Request.Context(), shopID(c), id); e != nil {
		fail(c, e)
		return
	}
	c.Status(204)
}
