package data

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz"
	"github.com/Gh0xE9/NextAssets/backend/biz/model"

	"gorm.io/gorm"
)

type AssetRepo struct {
	db            *gorm.DB
	scopeProjects []uint
	scoped        bool
}

func NewAssetRepo(db *gorm.DB) *AssetRepo {
	return &AssetRepo{db: db}
}

// RestrictToProjects returns a shallow copy that only sees assets linked to
// the given projects. An empty list matches nothing.
func (r *AssetRepo) RestrictToProjects(ids []uint) *AssetRepo {
	out := *r
	out.scoped = true
	out.scopeProjects = append([]uint(nil), ids...)
	return &out
}

func (r *AssetRepo) applyAssetScope(db *gorm.DB) *gorm.DB {
	if r == nil || !r.scoped {
		return db
	}
	if len(r.scopeProjects) == 0 {
		return db.Where("1 = 0")
	}
	return db.Where("id IN (SELECT asset_id FROM asset_tasks WHERE project_id IN ?)", r.scopeProjects)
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
	err := r.applyAssetScope(r.db.Model(&model.Asset{})).Where("ip = ?", ip).Find(&assets).Error
	return assets, err
}

func (r *AssetRepo) GetByDomain(domain string) ([]model.Asset, error) {
	var assets []model.Asset
	err := r.applyAssetScope(r.db.Model(&model.Asset{})).Where("domain = ?", domain).Find(&assets).Error
	return assets, err
}

func (r *AssetRepo) List(offset, limit int) ([]model.Asset, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var assets []model.Asset
	var total int64
	if err := r.applyAssetScope(r.db.WithContext(ctx).Model(&model.Asset{})).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := r.applyAssetScope(r.db.WithContext(ctx).Model(&model.Asset{})).Order("id DESC").Offset(offset).Limit(limit).Find(&assets).Error; err != nil {
		return nil, 0, err
	}
	return assets, total, nil
}

func (r *AssetRepo) ListByStatus(status int8, offset, limit int) ([]model.Asset, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var assets []model.Asset
	var total int64
	if err := r.applyAssetScope(r.db.WithContext(ctx).Model(&model.Asset{})).Where("status = ?", status).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := r.db.WithContext(ctx).Where("status = ?", status).Order("id DESC").Offset(offset).Limit(limit).Find(&assets).Error; err != nil {
		return nil, 0, err
	}
	return assets, total, nil
}

func (r *AssetRepo) GetIPsByDomain(domain string) ([]string, error) {
	var ips []string
	err := r.db.Model(&model.Asset{}).Where("domain = ? AND ip != ''", domain).Distinct().Pluck("ip", &ips).Error
	return ips, err
}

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

func (r *AssetRepo) GetByTag(tag string, offset, limit int) ([]model.Asset, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var assets []model.Asset
	var total int64

	if err := r.db.WithContext(ctx).Model(&model.Asset{}).Where("tags = ?", tag).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := r.db.WithContext(ctx).Where("tags = ?", tag).Order("id DESC").Offset(offset).Limit(limit).Find(&assets).Error; err != nil {
		return nil, 0, err
	}

	return assets, total, nil
}

// portMatchSQL matches ip.port against context.ports (string or numeric JSON arrays)
// and context.port, and ignores rows whose context is not valid JSON.
func portMatchSQL(values []string, negate bool) (string, []interface{}) {
	var parts []string
	var args []interface{}
	for _, raw := range values {
		v := strings.TrimSpace(strings.Trim(raw, "\""))
		if v == "" {
			continue
		}
		clause := `(context IS NOT NULL AND btrim(context) <> '' AND left(ltrim(context), 1) IN ('{', '[') AND (` +
			`context::jsonb->'ports' @> to_jsonb(?::text) OR context::jsonb->>'port' = ?`
		args = append(args, v, v)
		if _, err := strconv.Atoi(v); err == nil {
			clause += ` OR context::jsonb->'ports' @> to_jsonb(?::int)`
			args = append(args, v)
		}
		clause += `))`
		parts = append(parts, clause)
	}
	if len(parts) == 0 {
		if negate {
			return "TRUE", nil
		}
		return "FALSE", nil
	}
	joined := strings.Join(parts, " OR ")
	if negate {
		return "NOT (" + joined + ")", args
	}
	return "(" + joined + ")", args
}

func (r *AssetRepo) QueryByConds(conds []biz.QueryCond, offset, limit int) ([]model.Asset, int64, error) {
	if !biz.IsSafeQuery(conds) {
		return nil, 0, fmt.Errorf("unsafe query condition rejected")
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
			sql, args := portMatchSQL([]string{cond.Value}, cond.Op == "!=" || cond.Op == "<>" || cond.Op == "NOT IN")
			db = db.Where(sql, args...)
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

	conds := extractCondsFromExpr(expr)
	if !biz.IsSafeQuery(conds) {
		return nil, 0, biz.QueryErrorf("the query contains an unsupported field")
	}

	if err := checkQueryScope(expr, limit); err != nil {
		return nil, 0, biz.QueryErrorf("%v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var err error
	sqlWhere, args, err := BuildSQLFromExpr(expr)
	if err != nil {
		return nil, 0, biz.QueryErrorf("%v", err)
	}

	if sqlWhere == "" {
		sqlWhere = "1=1"
		args = []interface{}{}
	}

	if containsCIDRQuery(expr) {
		return r.queryWithCIDROptimization(sqlWhere, args, offset, limit)
	}

	db := r.applyAssetScope(r.db.WithContext(ctx).Model(&model.Asset{}))
	if sqlWhere != "" {
		db = db.Where(sqlWhere, args...)
	}
	var total int64
	var assets []model.Asset
	if err = db.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count: %w", err)
	}
	if err = db.Order("create_time DESC").Offset(offset).Limit(limit).Find(&assets).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to query data: %w", err)
	}
	return assets, total, nil
}

func checkQueryScope(expr biz.Expr, limit int) error {

	if containsContextQuery(expr) && limit > 50 {
		return fmt.Errorf("page size cannot exceed 50 when querying context fields")
	}

	return nil
}

func containsContextQuery(expr biz.Expr) bool {
	switch e := expr.(type) {
	case *biz.AndExpr:
		return containsContextQuery(e.Left) || containsContextQuery(e.Right)
	case *biz.OrExpr:
		return containsContextQuery(e.Left) || containsContextQuery(e.Right)
	case *biz.NotExpr:
		return containsContextQuery(e.Inner)
	case *biz.CondExpr:
		return biz.IsContextField(e.Field)
	}
	return false
}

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

			if !strings.HasSuffix(valueStr, "%") {
				return true
			}
		}
		return false
	}
	return false
}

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

func (r *AssetRepo) queryWithCIDROptimization(sqlWhere string, args []interface{}, offset, limit int) ([]model.Asset, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if r.scoped {
		if len(r.scopeProjects) == 0 {
			sqlWhere = sqlWhere + " AND 1=0"
		} else {
			sqlWhere = sqlWhere + " AND id IN (SELECT asset_id FROM asset_tasks WHERE project_id IN ?)"
			args = append(append([]interface{}{}, args...), r.scopeProjects)
		}
	}

	countSQL := fmt.Sprintf(`
		SELECT COUNT(*) 
		FROM assets 
		WHERE %s
	`, sqlWhere)

	var total int64
	if err := r.db.WithContext(ctx).Raw(countSQL, args...).Scan(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count: %w", err)
	}

	querySQL := fmt.Sprintf(`
		SELECT *
		FROM assets
		WHERE %s
		ORDER BY create_time DESC
		LIMIT %d OFFSET %d
	`, sqlWhere, limit, offset)

	var assets []model.Asset
	if err := r.db.WithContext(ctx).Raw(querySQL, args...).Scan(&assets).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to query data: %w", err)
	}

	return assets, total, nil
}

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

func (r *AssetRepo) QueryByExprSeek(expr biz.Expr, lastID int64, limit int) ([]model.Asset, error) {
	conds := extractCondsFromExpr(expr)
	if !biz.IsSafeQuery(conds) {
		return nil, fmt.Errorf("unsafe query expression rejected")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var err error
	sqlWhere, args, err := BuildSQLFromExpr(expr)
	if err != nil {
		return nil, fmt.Errorf("failed to build SQL: %w", err)
	}

	if sqlWhere == "" {
		sqlWhere = "1=1"
		args = []interface{}{}
	}

	db := r.applyAssetScope(r.db.WithContext(ctx).Model(&model.Asset{}))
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

func BuildSQLFromExpr(expr biz.Expr) (string, []interface{}, error) {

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

				cidrStr := fmt.Sprintf("%v", e.Value)
				cidrStr = strings.Trim(cidrStr, "\"")
				start, end := parseCIDR(cidrStr)
				if start == "" || end == "" {
					return "", []interface{}{}, fmt.Errorf("invalid CIDR: %v", e.Value)
				}

				sql = "ip_int BETWEEN (?::inet - '0.0.0.0'::inet) AND (?::inet - '0.0.0.0'::inet)"
				args = append(args, start, end)
			} else {

				ipVal := fmt.Sprintf("%v", e.Value)
				ipVal = strings.Trim(ipVal, "\"")
				sql = fmt.Sprintf("ip %s ?", op)
				args = append(args, ipVal)
			}
		case "ip.port":
			var vals []string
			if op == "IN" || op == "NOT IN" {
				switch v := e.Value.(type) {
				case []string:
					vals = v
				case string:
					vals = []string{v}
				}
			} else {
				vals = []string{fmt.Sprintf("%v", e.Value)}
			}
			var portArgs []interface{}
			sql, portArgs = portMatchSQL(vals, op == "!=" || op == "<>" || op == "NOT IN")
			args = append(args, portArgs...)
		case "web.title":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)

				val = strings.Trim(val, "\"")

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

				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("context::jsonb->>'title' %s ?", op)
				args = append(args, val)
			}
		case "web.similar_icon":
			val := fmt.Sprintf("%v", e.Value)

			val = strings.Trim(val, "\"")
			sql = fmt.Sprintf("context::jsonb->>'similar_icon' %s ?", op)
			args = append(args, val)
		case "domain":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)

				val = strings.Trim(val, "\"")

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

				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("domain %s ?", op)
				args = append(args, val)
			}
		case "hash":
			val := fmt.Sprintf("%v", e.Value)

			val = strings.Trim(val, "\"")
			sql = fmt.Sprintf("hash %s ?", op)
			args = append(args, val)
		case "protocol":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)

				val = strings.Trim(val, "\"")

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

				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("context::jsonb->>'protocol' %s ?", op)
				args = append(args, val)
			}
		case "component":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)

				val = strings.Trim(val, "\"")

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

				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("context::jsonb->>'component' %s ?", op)
				args = append(args, val)
			}
		case "country":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)

				val = strings.Trim(val, "\"")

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

				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("country %s ?", op)
				args = append(args, val)
			}
		case "province":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)

				val = strings.Trim(val, "\"")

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

				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("province %s ?", op)
				args = append(args, val)
			}
		case "country_code":
			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)

				val = strings.Trim(val, "\"")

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

				val = strings.Trim(val, "\"")
				sql = fmt.Sprintf("country_code %s ?", op)
				args = append(args, val)
			}
		case "status":
			val := fmt.Sprintf("%v", e.Value)

			val = strings.Trim(val, "\"")
			sql = fmt.Sprintf("status %s ?", op)
			args = append(args, val)
		case "create_time":
			val := fmt.Sprintf("%v", e.Value)

			val = strings.Trim(val, "\"")
			sql = fmt.Sprintf("create_time %s ?", op)
			args = append(args, val)
		case "update_time":
			val := fmt.Sprintf("%v", e.Value)

			val = strings.Trim(val, "\"")
			sql = fmt.Sprintf("update_time %s ?", op)
			args = append(args, val)
		default:

			if op == "~" {
				val := fmt.Sprintf("%v", e.Value)

				val = strings.Trim(val, "\"")

				if !strings.HasPrefix(val, "%") {
					val = "%" + val
				}
				if !strings.HasSuffix(val, "%") {
					val = val + "%"
				}
				if !contextFieldRe.MatchString(field) {
					return "", nil, fmt.Errorf("unsupported query field: %s", field)
				}

				sql = "context::jsonb->>? LIKE ?"
				args = append(args, field, val)
			} else {
				val := fmt.Sprintf("%v", e.Value)

				val = strings.Trim(val, "\"")
				if !contextFieldRe.MatchString(field) {
					return "", nil, fmt.Errorf("unsupported query field: %s", field)
				}
				sqlOp, ok := allowedCompareOps[op]
				if !ok {
					return "", nil, fmt.Errorf("unsupported operator: %s", op)
				}
				sql = "context::jsonb->>? " + sqlOp + " ?"
				args = append(args, field, val)
			}
		}
		return sql, args, nil
	}
	return "", nil, nil
}

var contextFieldRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

var allowedCompareOps = map[string]string{"=": "=", "==": "=", "!=": "!=", ">": ">", "<": "<", ">=": ">=", "<=": "<="}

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

func (r *AssetRepo) ListAllTags() ([]model.TagStat, error) {
	var tags []model.TagStat
	err := r.db.Table("tags").Select("id, name, count").Order("count DESC").Find(&tags).Error
	return tags, err
}

func (r *AssetRepo) ListAssetsByTag(tagName string, offset, limit int) ([]model.Asset, int64, error) {
	var tag model.TagStat
	if err := r.db.Table("tags").Where("name = ?", tagName).First(&tag).Error; err != nil {
		return nil, 0, err
	}

	var assetIDs []uint64
	if err := r.db.Table("assets_tags").Where("tags_id = ?", tag.ID).Pluck("assets_id", &assetIDs).Error; err != nil {
		return nil, 0, err
	}
	if len(assetIDs) == 0 {
		return []model.Asset{}, 0, nil
	}

	var total int64
	dbCount := r.db.Table("assets").Where("id IN ?", assetIDs)
	dbCount.Count(&total)

	var assets []model.Asset
	dbAssets := r.db.Table("assets").
		Where("id IN ?", assetIDs).
		Offset(offset).Limit(limit).
		Order("id DESC")
	err := dbAssets.Find(&assets).Error

	return assets, total, err
}
