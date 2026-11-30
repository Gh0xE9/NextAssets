package v1

import (
	"net/http"
	"strconv"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/gin-gonic/gin"
)

type UsersHandler struct{ svc *auth.Service }

func NewUsersHandler(svc *auth.Service) *UsersHandler { return &UsersHandler{svc: svc} }

func (h *UsersHandler) RegisterRoutes(r gin.IRoutes) {
	r.GET("", h.List)
	r.POST("", h.Create)
	r.GET("/:id", h.Get)
	r.PUT("/:id", h.Update)
	r.DELETE("/:id", h.Delete)
}

func (h *UsersHandler) List(c *gin.Context) {
	rows, err := h.svc.ListUsers()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list users"})
		return
	}
	out := make([]auth.PublicUser, 0, len(rows))
	for _, u := range rows {
		out = append(out, u.Public())
	}
	c.JSON(http.StatusOK, gin.H{"items": out, "total": len(out)})
}

func (h *UsersHandler) Get(c *gin.Context) {
	id, ok := userIDParam(c)
	if !ok {
		return
	}
	u, err := h.svc.GetUser(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}
	c.JSON(http.StatusOK, u.Public())
}

func (h *UsersHandler) Create(c *gin.Context) {
	var req struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
		Role        string `json:"role"`
		Enabled     *bool  `json:"enabled"`
		ProjectIDs  []uint `json:"project_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	u, err := h.svc.CreateUser(auth.CreateUserInput{
		Username: req.Username, Password: req.Password, DisplayName: req.DisplayName,
		Role: req.Role, Enabled: enabled, ProjectIDs: req.ProjectIDs,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, u.Public())
}

func (h *UsersHandler) Update(c *gin.Context) {
	id, ok := userIDParam(c)
	if !ok {
		return
	}
	var req struct {
		DisplayName *string `json:"display_name"`
		Role        *string `json:"role"`
		Enabled     *bool   `json:"enabled"`
		Password    *string `json:"password"`
		ProjectIDs  *[]uint `json:"project_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	u, err := h.svc.UpdateUser(auth.CurrentID(c), id, auth.UpdateUserInput{
		DisplayName: req.DisplayName, Role: req.Role, Enabled: req.Enabled,
		Password: req.Password, ProjectIDs: req.ProjectIDs,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, u.Public())
}

func (h *UsersHandler) Delete(c *gin.Context) {
	id, ok := userIDParam(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteUser(auth.CurrentID(c), id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Deleted"})
}

func userIDParam(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid id"})
		return 0, false
	}
	return uint(id), true
}
