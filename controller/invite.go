package controller

import (
	"encoding/json"
	"go-file/common"
	"go-file/model"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type InviteCodeDTO struct {
	Id          int    `json:"id"`
	Code        string `json:"code"`
	CreatorId   int    `json:"creatorId"`
	CreatorName string `json:"creatorName"`
	MaxUses     int    `json:"maxUses"`
	UsedCount   int    `json:"usedCount"`
	Role        int    `json:"role"`
	VipDays     int    `json:"vipDays"`
	ExpiresAt   int64  `json:"expiresAt"`
	Status      int    `json:"status"`
	State       string `json:"state"`
	Remark      string `json:"remark"`
	CreatedAt   int64  `json:"createdAt"`
	LastUsedAt  int64  `json:"lastUsedAt"`
}

func toInviteCodeDTO(ic *model.InviteCode, now time.Time) InviteCodeDTO {
	return InviteCodeDTO{
		Id:          ic.Id,
		Code:        ic.Code,
		CreatorId:   ic.CreatorId,
		CreatorName: ic.CreatorName,
		MaxUses:     ic.MaxUses,
		UsedCount:   ic.UsedCount,
		Role:        ic.Role,
		VipDays:     ic.VipDays,
		ExpiresAt:   ic.ExpiresAt,
		Status:      ic.Status,
		State:       ic.StateLabel(now),
		Remark:      ic.Remark,
		CreatedAt:   ic.CreatedAt,
		LastUsedAt:  ic.LastUsedAt,
	}
}

func CheckInviteCode(c *gin.Context) {
	code := c.Query("code")
	if code == "" {
		code = c.Query("invite")
	}
	res := model.CheckInviteCode(code, time.Now())
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": res.Message,
		"data":    res,
	})
}

func ListInviteCodes(c *gin.Context) {
	keyword := c.Query("keyword")
	state := c.Query("state")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "15"))

	now := time.Now()
	codes, total, err := model.ListInviteCodes(keyword, state, page, pageSize, now)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	items := make([]InviteCodeDTO, 0, len(codes))
	for _, ic := range codes {
		items = append(items, toInviteCodeDTO(ic, now))
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"items":    items,
			"total":    total,
			"page":     page,
			"pageSize": pageSize,
		},
	})
}

type CreateInviteCodeRequest struct {
	Count      int    `json:"count"`
	CustomCode string `json:"customCode"`
	MaxUses    int    `json:"maxUses"`
	Role       int    `json:"role"`
	VipDays    int    `json:"vipDays"`
	ExpireDays int    `json:"expireDays"`
	ExpiresAt  int64  `json:"expiresAt"`
	Remark     string `json:"remark"`
}

func CreateInviteCodes(c *gin.Context) {
	var req CreateInviteCodeRequest
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "无效的参数",
		})
		return
	}
	if req.Role == 0 {
		req.Role = common.RoleCommonUser
	}
	now := time.Now()
	expiresAt := req.ExpiresAt
	if expiresAt == 0 && req.ExpireDays > 0 {
		expiresAt = now.AddDate(0, 0, req.ExpireDays).Unix()
	}

	codes, err := model.CreateInviteCodes(model.CreateInviteCodesParams{
		CreatorId:   c.GetInt("id"),
		CreatorName: c.GetString("username"),
		Count:       req.Count,
		CustomCode:  req.CustomCode,
		MaxUses:     req.MaxUses,
		Role:        req.Role,
		VipDays:     req.VipDays,
		ExpiresAt:   expiresAt,
		Remark:      req.Remark,
	})
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	items := make([]InviteCodeDTO, 0, len(codes))
	for _, ic := range codes {
		items = append(items, toInviteCodeDTO(ic, now))
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    items,
	})
}

type UpdateInviteCodeRequest struct {
	Status    *int    `json:"status"`
	MaxUses   *int    `json:"maxUses"`
	ExpiresAt *int64  `json:"expiresAt"`
	Remark    *string `json:"remark"`
}

func UpdateInviteCode(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "无效的邀请码 ID",
		})
		return
	}
	var req UpdateInviteCodeRequest
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "无效的参数",
		})
		return
	}
	ic, err := model.GetInviteCodeById(id)
	if err != nil || ic == nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "邀请码不存在",
		})
		return
	}

	updates := map[string]interface{}{}
	if req.Status != nil {
		if *req.Status != model.InviteCodeStatusEnabled && *req.Status != model.InviteCodeStatusDisabled {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无效的状态值",
			})
			return
		}
		updates["status"] = *req.Status
	}
	if req.MaxUses != nil {
		if *req.MaxUses < 0 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "可用次数不能为负数",
			})
			return
		}
		updates["max_uses"] = *req.MaxUses
	}
	if req.ExpiresAt != nil {
		if *req.ExpiresAt < 0 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无效的过期时间",
			})
			return
		}
		updates["expires_at"] = *req.ExpiresAt
	}
	if req.Remark != nil {
		updates["remark"] = strings.TrimSpace(*req.Remark)
	}

	if len(updates) > 0 {
		if err := model.DB.Model(ic).Updates(updates).Error; err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	}
	updated, _ := model.GetInviteCodeById(id)
	if updated == nil {
		updated = ic
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    toInviteCodeDTO(updated, time.Now()),
	})
}

func DeleteInviteCode(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "无效的邀请码 ID",
		})
		return
	}
	if err := model.DB.Where("id = ?", id).Delete(&model.InviteCode{}).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "邀请码已删除",
	})
}

func ListInviteRecords(c *gin.Context) {
	code := c.Query("code")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "15"))

	records, total, err := model.ListInviteRecords(code, 0, page, pageSize)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"items":    records,
			"total":    total,
			"page":     page,
			"pageSize": pageSize,
		},
	})
}
