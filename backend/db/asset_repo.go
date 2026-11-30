package data

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Gh0xE9/NextAssets/backend/biz"
	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"net"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"
)

type AssetRepo struct {
	db *gorm.DB
}

func NewAssetRepo(db *gorm.DB) *AssetRepo {
	return &AssetRepo{db}
}

func (r *AssetRepo) Create(asset *model.Asset) error {
	return r.db.Create(asset).Error
}

func (r *AssetRepo) Update(asset *model.Asset) error {
	return r.db.Save(asset).Error
}

func (r *AssetRepo) Delete(id int64) error {
	return r.db.Delete(&model.Asset{}, id).Error
}

func (r *AssetRepo) GetByID(id int64) (*model.Asset, error) {
	var asset model.Asset
	err := r.db.First(&asset, id).Error
	return &asset, err
}

func (r *AssetRepo) GetByHash(hash string) (*model.Asset, error) {
	var asset model.Asset
	err := r.db.Where("hash = ?", hash).First(&asset).Error
	return &asset, err
}

func (r *AssetRepo) GetByIP(ip string) ([]model.Asset, error) {
	var assets []model.Asset
	err := r.db.Where("ip = ?", ip).Find(&assets).Error
	return assets, err
}

func (r *AssetRepo) GetByDomain(domain string) ([]model.Asset, error) {
	var assets []model.Asset
	err := r.db.Where("domain = ?", domain).Find(&assets).Error
	return assets, err
}

func (r *AssetRepo) List(offset, limit int) ([]model.Asset, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var assets []model.Asset
	var total int64
	if err := r.db.WithContext(ctx).Model(&model.Asset{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	// 优先用 id 排序，确保用到主键索引
	if err := r.db.WithContext(ctx).Order("id DESC").Offset(offset).Limit(limit).Find(&assets).Error; err != nil {
		return nil, 0, err
	}
	return assets, total, nil
}

func (r *AssetRepo) ListByStatus(status int8, offset, limit int) ([]model.Asset, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var assets []model.Asset
	var total int64
	if err := r.db.WithContext(ctx).Model(&model.Asset{}).Where("status = ?", status).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := r.db.WithContext(ctx).Where("status = ?", status).Order("id DESC").Offset(offset).Limit(limit).Find(&assets).Error; err != nil {
		return nil, 0, err
	}
	return assets, total, nil
}

// 通过域名查所有唯一IP
func (r *AssetRepo) GetIPsByDomain(domain string) ([]string, error) {
	var ips []string
	err := r.db.Model(&model.Asset{}).Where("domain = ? AND ip != ''", domain).Distinct().Pluck("ip", &ips).Error
	return ips, err
}

// 统计域名绑定的唯一IP数量
func (r *AssetRepo) CountIPsByDomain(domain string) (int64, error) {
	var count int64
	err := r.db.Model(&model.Asset{}).Where("domain = ? AND ip != ''", domain).Distinct("ip").Count(&count).Error
	return count, err
}

func (r *AssetRepo) ListDomainsPaged(offset, limit int) ([]string, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var domains []string
	var total int64
	if err := r.db.WithContext(ctx).Model(&model.Asset{}).Where("domain != ''").Distinct().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	// 用 domain 索引排序
	if err := r.db.WithContext(ctx).Model(&model.Asset{}).Where("domain != ''").Distinct().Order("domain").Offset(offset).Limit(limit).Pluck("domain", &domains).Error; err != nil {
		return nil, 0, err
	}
	return domains, total, nil
}

func (r *AssetRepo) GetDomainsByIP(ip string) ([]string, error) {
	var domains []string
	err := r.db.Model(&model.Asset{}).Where("ip = ? AND domain != ''", ip).Distinct().Pluck("domain", &domains).Error
	return domains, err
}

// GetByTag 根据标签查询资产
func (r *AssetRepo) GetByTag(tag string, offset, limit int) ([]model.Asset, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var assets []model.Asset
	var total int64

	// 统计总数
	if err := r.db.WithContext(ctx).Model(&model.Asset{}).Where("tags = ?", tag).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 查询数据
	if err := r.db.WithContext(ctx).Where("tags = ?", tag).Order("id DESC").Offset(offset).Limit(limit).Find(&assets).Error; err != nil {
		return nil, 0, err
	}

	return assets, total, nil
}

func (r *AssetRepo) QueryByConds(conds []biz.QueryCond, offset, limit int) ([]model.Asset, int64, error) {
	if !biz.IsSafeQuery(conds) {
		return nil, 0, fmt.Errorf("不安全的查询条件，已拒绝执行")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	db := r.db.WithContext(ctx).Model(&model.Asset{})
	for _, cond := range conds {
		switch cond.Field {
		case "ip":
			if strings.Contains(cond.Value, "/") {
				start, end := parseCIDR(cond.Value)
				db = db.Where("ip::inet - '0.0.0.0'::inet BETWEEN ?::inet - '0.0.0.0'::inet AND ?::inet - '0.0.0.0'::inet", start, end)
			} else if strings.Contains(cond.Value, "%") {
				db = db.Where("ip LIKE ?", cond.Value)
			} else {
				db = db.Where("ip = ?", cond.Value)
			}
		case "ip.port":
			db = db.Where("context::jsonb->'ports' @> ?::jsonb", cond.Value)
		case "web.title":
			db = db.Where("context::jsonb->>'title' LIKE ?", "%"+cond.Value+"%")
		case "web.similar_icon":
			db = db.Where("context::jsonb->>'similar_icon' = ?", cond.Value)
		case "domain":
			db = db.Where("domain LIKE ?", "%"+cond.Value+"%")
		case "hash":
			db = db.Where("hash = ?", cond.Value)
		}
	}
	var total int64
	db.Count(&total)
	var assets []model.Asset
	var err error
	err = db.Order("create_time DESC").Offset(offset).Limit(limit).Find(&assets).Error
	return assets, total, err
}

func (r *AssetRepo) QueryByExpr(expr biz.Expr, offset, limit int) ([]model.Asset, int64, error) {
	// 递归提取所有条件，做安全检查
	conds := extractCondsFromExpr(expr)
	if !biz.IsSafeQuery(conds) {
		return nil, 0, fmt.Errorf("不安全的查询表达式，已拒绝执行")
	}

	// 检查查询范围，避免过大范围查询
	if err := checkQueryScope(expr, limit); err != nil {
		return nil, 0, err
	}

	// 增加超时时间到30秒，适应大数据量查询
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var err error
	sqlWhere, args, err := BuildSQLFromExpr(expr)
	if err != nil {
		return nil, 0, fmt.Errorf("构建SQL失败: %w", err)
	}
	fmt.Printf("[DEBUG] QueryByExpr SQL: %s, args: %v\n", sqlWhere, args)

	// 如果sqlWhere为空，使用默认条件避免SQL语法错误
	if sqlWhere == "" {
		sqlWhere = "1=1"
		args = []interface{}{}
	}

	// 检查是否包含CIDR查询，如果是则使用优化策略
	if containsCIDRQuery(expr) {
		return r.queryWithCIDROptimization(sqlWhere, args, offset, limit)
	}

	// 检查是否包含context字段查询，如果是则限制分页量
	if containsContextQuery(expr) && limit > 50 {
		return nil, 0, fmt.Errorf("包含context字段查询时，分页量不能超过50")
	}

	db := r.db.WithContext(ctx).Model(&model.Asset{})
	if sqlWhere != "" {
		db = db.Where(sqlWhere, args...)
	}
	var total int64
	var assets []model.Asset
	if err = db.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计总数失败: %w", err)
	}
	if err = db.Order("create_time DESC").Offset(offset).Limit(limit).Find(&assets).Error; err != nil {
		return nil, 0, fmt.Errorf("查询数据失败: %w", err)
	}
	return assets, total, nil
}

// checkQueryScope 检查查询范围，避免过大范围查询
func checkQueryScope(expr biz.Expr, limit int) error {
	// 检查是否包含context字段查询
	if containsContextQuery(expr) && limit > 50 {
		return fmt.Errorf("包含context字段查询时，分页量不能超过50")
	}

	// 移除模糊查询前缀匹配限制，现在支持包含查询
	// if containsNonPrefixFuzzyQuery(expr) {
	// 	return fmt.Errorf("模糊查询仅支持前缀匹配，请使用 'abc%' 格式")
	// }

	return nil
}

// containsContextQuery 检查是否包含context字段查询
func containsContextQuery(expr biz.Expr) bool {
	switch e := expr.(type) {
	case *biz.AndExpr:
		return containsContextQuery(e.Left) || containsContextQuery(e.Right)
	case *biz.OrExpr:
		return containsContextQuery(e.Left) || containsContextQuery(e.Right)
	case *biz.NotExpr:
		return containsContextQuery(e.Inner)
	case *biz.CondExpr:
		// 检查是否包含context相关字段
		contextFields := []string{"ip.port", "web.title", "web.similar_icon", "protocol", "component"}
		for _, field := range contextFields {
			if e.Field == field {
				return true
			}
		}
		return false
	}
	return false
}

// containsNonPrefixFuzzyQuery 检查是否包含非前缀模糊查询
func containsNonPrefixFuzzyQuery(expr biz.Expr) bool {
	switch e := expr.(type) {
	case *biz.AndExpr:
		return containsNonPrefixFuzzyQuery(e.Left) || containsNonPrefixFuzzyQuery(e.Right)
	case *biz.OrExpr:
		return containsNonPrefixFuzzyQuery(e.Left) || containsNonPrefixFuzzyQuery(e.Right)
	case *biz.NotExpr:
		return containsNonPrefixFuzzyQuery(e.Inner)
	case *biz.CondExpr:
		if e.Op == "~" {
			valueStr := fmt.Sprintf("%v", e.Value)
			// 检查是否以%结尾（前缀匹配）
			if !strings.HasSuffix(valueStr, "%") {
				return true
			}
		}
		return false
	}
	return false
}

// containsCIDRQuery 检查查询表达式是否包含CIDR查询
func containsCIDRQuery(expr biz.Expr) bool {
	switch e := expr.(type) {
	case *biz.AndExpr:
		return containsCIDRQuery(e.Left) || containsCIDRQuery(e.Right)
	case *biz.OrExpr:
		return containsCIDRQuery(e.Left) || containsCIDRQuery(e.Right)
	case *biz.NotExpr:
		return containsCIDRQuery(e.Inner)
	case *biz.CondExpr:
		if e.Field == "ip" {
			valueStr := fmt.Sprintf("%v", e.Value)
			return strings.Contains(valueStr, "/")
		}
		return false
	}
	return false
}

// queryWithCIDROptimization 针对CIDR查询的优化策略
func (r *AssetRepo) queryWithCIDROptimization(sqlWhere string, args []interface{}, offset, limit int) ([]model.Asset, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 使用子查询优化CIDR查询
	// 先统计总数
	countSQL := fmt.Sprintf(`
		SELECT COUNT(*) 
		FROM assets 
		WHERE %s
	`, sqlWhere)

	var total int64
	if err := r.db.WithContext(ctx).Raw(countSQL, args...).Scan(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计总数失败: %w", err)
	}

	// 查询数据
	querySQL := fmt.Sprintf(`
		SELECT *
		FROM assets
		WHERE %s
		ORDER BY create_time DESC
		LIMIT %d OFFSET %d
	`, sqlWhere, limit, offset)

	var assets []model.Asset
	if err := r.db.WithContext(ctx).Raw(querySQL, args...).Scan(&assets).Error; err != nil {
		return nil, 0, fmt.Errorf("查询数据失败: %w", err)
	}

	return assets, total, nil
}

// 游标分页：按 id 倒序
func (r *AssetRepo) ListSeek(lastID int64, limit int) ([]model.Asset, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var assets []model.Asset
	query := r.db.WithContext(ctx).Order("id DESC").Limit(limit)
	if lastID > 0 {
		query = query.Where("id < ?", lastID)
	}
	err := query.Find(&assets).Error
	return assets, err
}

// DSL 查询游标分页：按 id 倒序
func (r *AssetRepo) QueryByExprSeek(expr biz.Expr, lastID int64, limit int) ([]model.Asset, error) {
	conds := extractCondsFromExpr(expr)
	if !biz.IsSafeQuery(conds) {
		return nil, fmt.Errorf("不安全的查询表达式，已拒绝执行")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var err error
	sqlWhere, args, err := BuildSQLFromExpr(expr)
	if err != nil {
		return nil, fmt.Errorf("构建SQL失败: %w", err)
	}

	// 如果sqlWhere为空，使用默认条件避免SQL语法错误
	if sqlWhere == "" {
		sqlWhere = "1=1"
		args = []interface{}{}
	}

	db := r.db.WithContext(ctx).Model(&model.Asset{})
	db = db.Where(sqlWhere, args...)
	if lastID > 0 {
		db = db.Where("id < ?", lastID)
	}
	var assets []model.Asset
	if err = db.Order("id DESC").Limit(limit).Find(&assets).Error; err != nil {
		return nil, err
	}
	return assets, nil
}

// BuildSQLFromExpr 递归将AST转为SQL片段和参数
func BuildSQLFromExpr(expr biz.Expr) (string, []interface{}, error) {
	// 在每次递归返回前打印 SQL 片段和参数
	fmt.Printf("[DEBUG] BuildSQLFromExpr: expr=%v\n", expr)

	// 如果表达式为nil，返回默认条件
	if expr == nil {
		return "1=1", []interface{}{}, nil
	}

	switch e := expr.(type) {
	case *biz.AndExpr:
		lsql, largs, lerr := BuildSQLFromExpr(e.Left)
		if lerr != nil {
			return "", nil, lerr
		}
		rsql, rargs, rerr := BuildSQLFromExpr(e.Right)
		if rerr != nil {
			return "", nil, rerr
		}
		return fmt.Sprintf("(%s AND %s)", lsql, rsql), append(largs, rargs...), nil
	case *biz.OrExpr:
		lsql, largs, lerr := BuildSQLFromExpr(e.Left)
		if lerr != nil {
			return "", nil, lerr
		}
		rsql, rargs, rerr := BuildSQLFromExpr(e.Right)
		if rerr != nil {
			return "", nil, rerr
		}
		return fmt.Sprintf("(%s OR %s)", lsql, rsql), append(largs, rargs...), nil
	case *biz.NotExpr:
		sql, args, ierr := BuildSQLFromExpr(e.Inner)
		if ierr != nil {
			return "", nil, ierr
		}
		return fmt.Sprintf("(NOT %s)", sql), args, nil
	case *biz.CondExpr:
		field := e.Field
		op := strings.ToUpper(e.Op)
		var sql string
		var args []interface{}
		// 字段映射
		switch field {
		case "ip":
			if op == "IN" || op == "NOT IN" {
				vals := e.Value.([]string)
				placeholders := strings.Repeat("?,", len(vals))
				placeholders = placeholders[:len(placeholders)-1]
				sql = fmt.Sprintf("ip %s (%s)", op, placeholders)
				for _, v := range vals {
					args = append(args, v)
				}
			} else if (op == "=" || op == "==") && strings.Contains(fmt.Sprintf("%v", e.Value), "/") {
				// 支持 ip="CIDR"
				cidrStr := fmt.Sprintf("%v", e.Value)
				cidrStr = strings.Trim(cidrStr, "\"") // 去除前后引号
				start, end := parseCIDR(cidrStr)
				if start == "" || end == "" {
					return "", []interface{}{}, fmt.Errorf("CIDR 解析失败: %v", e.Value)
				}
				// 使用ip_int生成列优化CIDR查询
				sql = "ip_int BETWEEN (?::inet - '0.0.0.0'::inet) AND (?::inet - '0.0.0.0'::inet)"
				args = append(args, start, end)
			} else {
				// 普通 ip 查询，参数自动去除引号
				ipVal := fmt.Sprintf("%v", e.Value)
				ipVal = strings.Trim(ipVal, "\"")
				sql = fmt.Sprintf("ip %s ?", op)
				args = append(args, ipVal)
			}
		case "ip.port":
			// 参数需为合法 JSON 字符串
			jsonVal, _ := json.Marshal(e.Value)
			if op == "IN" || op == "NOT IN" {
				vals := e.Value.([]string)
				var conds []string
				for _, v := range vals {
					jv, _ := json.Marshal(v)
					conds = append(conds, "context::jsonb->'ports' @> ?::jsonb")
					args = append(args, string(jv))
				}
				joinOp := "OR"
				if op == "NOT IN" {
					joinOp = "AND NOT"
				}
				sql = fmt.Sprintf("(%s)", strings.Join(conds, fmt.Sprintf(" %s ", joinOp)))
			} else {
				sql = "context::jsonb->'ports' @> ?::jsonb"
				args = append(args, string(jsonVal))
			}
		case "web.title":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				// 支持包含查询，自动添加%包围
				if !strings.HasPrefix(val, "%") {
					val = "%" + val
				}
				if !strings.HasSuffix(val, "%") {
					val = val + "%"
				}
				sql = "context::jsonb->>'title' LIKE ?"
				args = append(args, val)
			} else {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("context::jsonb->>'title' %s ?", op)
				args = append(args, val)
			}
		case "web.similar_icon":
			val := fmt.Sprintf("%v", e.Value)
			// 去除可能的引号
			val = strings.Trim(val, "\"")
			sql = fmt.Sprintf("context::jsonb->>'similar_icon' %s ?", op)
			args = append(args, val)
		case "domain":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				// 支持包含查询，自动添加%包围
				if !strings.HasPrefix(val, "%") {
					val = "%" + val
				}
				if !strings.HasSuffix(val, "%") {
					val = val + "%"
				}
				sql = "domain LIKE ?"
				args = append(args, val)
			} else {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("domain %s ?", op)
				args = append(args, val)
			}
		case "hash":
			val := fmt.Sprintf("%v", e.Value)
			// 去除可能的引号
			val = strings.Trim(val, "\"")
			sql = fmt.Sprintf("hash %s ?", op)
			args = append(args, val)
		case "protocol":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				// 支持包含查询，自动添加%包围
				if !strings.HasPrefix(val, "%") {
					val = "%" + val
				}
				if !strings.HasSuffix(val, "%") {
					val = val + "%"
				}
				sql = "context::jsonb->>'protocol' LIKE ?"
				args = append(args, val)
			} else {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("context::jsonb->>'protocol' %s ?", op)
				args = append(args, val)
			}
		case "component":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				// 支持包含查询，自动添加%包围
				if !strings.HasPrefix(val, "%") {
					val = "%" + val
				}
				if !strings.HasSuffix(val, "%") {
					val = val + "%"
				}
				sql = "context::jsonb->>'component' LIKE ?"
				args = append(args, val)
			} else {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("context::jsonb->>'component' %s ?", op)
				args = append(args, val)
			}
		case "country":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				// 支持包含查询，自动添加%包围
				if !strings.HasPrefix(val, "%") {
					val = "%" + val
				}
				if !strings.HasSuffix(val, "%") {
					val = val + "%"
				}
				sql = "country LIKE ?"
				args = append(args, val)
			} else {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("country %s ?", op)
				args = append(args, val)
			}
		case "province":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				// 支持包含查询，自动添加%包围
				if !strings.HasPrefix(val, "%") {
					val = "%" + val
				}
				if !strings.HasSuffix(val, "%") {
					val = val + "%"
				}
				sql = "province LIKE ?"
				args = append(args, val)
			} else {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("province %s ?", op)
				args = append(args, val)
			}
		case "country_code":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				// 支持包含查询，自动添加%包围
				if !strings.HasPrefix(val, "%") {
					val = "%" + val
				}
				if !strings.HasSuffix(val, "%") {
					val = val + "%"
				}
				sql = "country_code LIKE ?"
				args = append(args, val)
			} else {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("country_code %s ?", op)
				args = append(args, val)
			}
		case "status":
			val := fmt.Sprintf("%v", e.Value)
			// 去除可能的引号
			val = strings.Trim(val, "\"")
			sql = fmt.Sprintf("status %s ?", op)
			args = append(args, val)
		case "create_time":
			val := fmt.Sprintf("%v", e.Value)
			// 去除可能的引号
			val = strings.Trim(val, "\"")
			sql = fmt.Sprintf("create_time %s ?", op)
			args = append(args, val)
		case "update_time":
			val := fmt.Sprintf("%v", e.Value)
			// 去除可能的引号
			val = strings.Trim(val, "\"")
			sql = fmt.Sprintf("update_time %s ?", op)
			args = append(args, val)
		default:
			// 兜底支持 context 任意key，支持包含查询
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				// 支持包含查询，自动添加%包围
				if !strings.HasPrefix(val, "%") {
					val = "%" + val
				}
				if !strings.HasSuffix(val, "%") {
					val = val + "%"
				}
				if !contextFieldRe.MatchString(field) {
					return "", nil, fmt.Errorf("不支持的查询字段: %s", field)
				}
				// 字段名也走参数占位符,不拼进 SQL
				sql = "context::jsonb->>? LIKE ?"
				args = append(args, field, val)
			} else {
				val := fmt.Sprintf("%v", e.Value)
				// 去除可能的引号
				val = strings.Trim(val, "\"")
				if !contextFieldRe.MatchString(field) {
					return "", nil, fmt.Errorf("不支持的查询字段: %s", field)
				}
				sqlOp, ok := allowedCompareOps[op]
				if !ok {
					return "", nil, fmt.Errorf("不支持的运算符: %s", op)
				}
				sql = "context::jsonb->>? " + sqlOp + " ?"
				args = append(args, field, val)
			}
		}
		return sql, args, nil
	}
	return "", nil, nil
}

// contextFieldRe 允许作为 context JSON 键查询的字段名
var contextFieldRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// allowedCompareOps DSL 运算符 → 固定 SQL 运算符(白名单)
var allowedCompareOps = map[string]string{"=": "=", "==": "=", "!=": "!=", ">": ">", "<": "<", ">=": ">=", "<=": "<="}

// parseCIDR 工具函数，返回起止IP字符串
func parseCIDR(cidr string) (string, string) {
	ip, ipnet, err := net.ParseCIDR(cidr)
	if err != nil {
		return "", ""
	}
	start := ip.Mask(ipnet.Mask)
	end := make(net.IP, len(start))
	copy(end, start)
	for i := len(end) - 1; i >= 0; i-- {
		end[i] |= ^ipnet.Mask[i]
	}
	return start.String(), end.String()
}

func (r *AssetRepo) DB() *gorm.DB {
	return r.db
}

// 递归提取所有条件
func extractCondsFromExpr(expr biz.Expr) []biz.QueryCond {
	var conds []biz.QueryCond
	switch e := expr.(type) {
	case *biz.AndExpr:
		conds = append(conds, extractCondsFromExpr(e.Left)...)
		conds = append(conds, extractCondsFromExpr(e.Right)...)
	case *biz.OrExpr:
		conds = append(conds, extractCondsFromExpr(e.Left)...)
		conds = append(conds, extractCondsFromExpr(e.Right)...)
	case *biz.NotExpr:
		conds = append(conds, extractCondsFromExpr(e.Inner)...)
	case *biz.CondExpr:
		conds = append(conds, biz.QueryCond{Field: e.Field, Op: e.Op, Value: fmt.Sprintf("%v", e.Value)})
	}
	return conds
}

// ListAllTags 查询所有标签及数量
func (r *AssetRepo) ListAllTags() ([]model.TagStat, error) {
	var tags []model.TagStat
	err := r.db.Table("tags").Select("id, name, count").Order("count DESC").Find(&tags).Error
	return tags, err
}

// ListAssetsByTag 查询某标签下的资产（精确匹配标签名）
func (r *AssetRepo) ListAssetsByTag(tagName string, offset, limit int) ([]model.Asset, int64, error) {
	var tag model.TagStat
	if err := r.db.Table("tags").Where("name = ?", tagName).First(&tag).Error; err != nil {
		fmt.Printf("[DEBUG] 查找标签SQL: SELECT * FROM tags WHERE name = '%s'\n", tagName)
		fmt.Printf("[DEBUG] 查找标签出错: %v\n", err)
		return nil, 0, err
	}
	fmt.Printf("[DEBUG] 查找到标签: id=%d, name=%s\n", tag.ID, tag.Name)

	// 查所有assets_id
	var assetIDs []uint64
	if err := r.db.Table("assets_tags").Where("tags_id = ?", tag.ID).Pluck("assets_id", &assetIDs).Error; err != nil {
		fmt.Printf("[DEBUG] 查找assets_tags SQL: SELECT assets_id FROM assets_tags WHERE tags_id = %d\n", tag.ID)
		fmt.Printf("[DEBUG] 查找assets_tags出错: %v\n", err)
		return nil, 0, err
	}
	fmt.Printf("[DEBUG] 查找到assets_id: %v\n", assetIDs)
	if len(assetIDs) == 0 {
		fmt.Println("[DEBUG] 没有关联资产，返回空")
		return []model.Asset{}, 0, nil
	}

	// 查总数
	var total int64
	dbCount := r.db.Table("assets").Where("id IN ?", assetIDs)
	dbCount.Count(&total)
	fmt.Printf("[DEBUG] 统计资产总数SQL: SELECT COUNT(*) FROM assets WHERE id IN (%v) => %d\n", assetIDs, total)

	// 查数据
	var assets []model.Asset
	dbAssets := r.db.Table("assets").
		Where("id IN ?", assetIDs).
		Offset(offset).Limit(limit).
		Order("id DESC")
	err := dbAssets.Find(&assets).Error
	fmt.Printf("[DEBUG] 查询资产SQL: SELECT * FROM assets WHERE id IN (%v) ORDER BY id DESC LIMIT %d OFFSET %d\n", assetIDs, limit, offset)
	fmt.Printf("[DEBUG] 查询到资产数量: %d\n", len(assets))

	return assets, total, err
}
