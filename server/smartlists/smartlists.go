// Package smartlists finds the devices of smart device lists, which choose them from other lists.
package smartlists

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/PaulChristophel/agartha/server/devices"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/teams"
	"gorm.io/gorm"
)

const maxConditions = 50

var (
	key      = regexp.MustCompile(`^[A-Za-z_][\w.]{0,199}$`)
	slugPart = regexp.MustCompile(`\W+`)
)

// Normalize gives the parts of a filter that are missing an empty list, so that clients see lists.
func Normalize(filter *model.SmartFilter) {
	for _, part := range []*[]string{&filter.Names, &filter.Groups} {
		if *part == nil {
			*part = []string{}
		}
	}
	for _, part := range []*[]model.Condition{&filter.Variables, &filter.Facts} {
		if *part == nil {
			*part = []model.Condition{}
		}
	}
	if filter.Sources == nil {
		filter.Sources = []uint{}
	}
}

// Validate returns what is wrong with a filter, or an empty text.
func Validate(filter model.SmartFilter) string {
	if len(filter.Sources)+len(filter.Names)+len(filter.Groups)+len(filter.Variables)+len(filter.Facts) > maxConditions {
		return fmt.Sprintf("A filter can have at most %d parts.", maxConditions)
	}
	for _, pattern := range filter.Names {
		if pattern == "" || len(pattern) > 255 || !validPattern(pattern) {
			return fmt.Sprintf("%q is no valid pattern for names.", pattern)
		}
	}
	for _, group := range filter.Groups {
		if group == "" || len(group) > 255 {
			return "Group names can't be empty."
		}
	}
	for _, condition := range slices.Concat(filter.Variables, filter.Facts) {
		switch {
		case !key.MatchString(condition.Key):
			return fmt.Sprintf("%q is no valid name of a variable or fact.", condition.Key)
		case len(condition.Value) > 1000 || !validPattern(condition.Value):
			return fmt.Sprintf("%q is no valid pattern for %s.", condition.Value, condition.Key)
		}
	}
	return ""
}

func validPattern(pattern string) bool {
	_, err := compile(pattern)
	return err == nil
}

// compile turns a pattern with *, ? and [abc] or [!abc] into a regular expression. Unlike in
// path.Match, * also matches slashes, since values such as paths aren't file names here.
func compile(pattern string) (*regexp.Regexp, error) {
	var expression strings.Builder
	expression.WriteString("^")
	runes := []rune(pattern)
	for i := 0; i < len(runes); i++ {
		switch runes[i] {
		case '*':
			expression.WriteString(".*")
		case '?':
			expression.WriteString(".")
		case '[':
			end := slices.Index(runes[i+1:], ']')
			if end < 1 {
				return nil, fmt.Errorf("unclosed [ in %q", pattern)
			}
			class := string(runes[i+1 : i+1+end])
			negated := strings.HasPrefix(class, "!")
			class = strings.TrimPrefix(class, "!")
			if class == "" {
				return nil, fmt.Errorf("empty [] in %q", pattern)
			}
			expression.WriteString("[")
			if negated {
				expression.WriteString("^")
			}
			expression.WriteString(strings.NewReplacer(`\`, `\\`, "[", `\[`, "^", `\^`).Replace(class))
			expression.WriteString("]")
			i += end + 1
		default:
			expression.WriteString(regexp.QuoteMeta(string(runes[i])))
		}
	}
	expression.WriteString("$")
	return regexp.Compile(expression.String())
}

// Resolved is what a filter found.
type Resolved struct {
	List model.DeviceList
	// Sources tell for each device the list that it came from.
	Sources map[string]uint
	// Warnings tell what was left out or changed.
	Warnings []string
}

// Usable decides whether the devices of a list may be used, for runs that start unattended.
type Usable func(model.Inventory) bool

// Resolve finds the devices that a filter chooses among the lists that the user may use. Each source
// list becomes a group of its own, which holds the variables that the list sets for all of its devices.
func Resolve(ctx context.Context, database *gorm.DB, user uint, filter model.SmartFilter, usable Usable) (Resolved, error) {
	found := Resolved{List: model.DeviceList{Devices: []model.Device{}}, Sources: map[string]uint{}}
	query := database.WithContext(ctx).Where(teams.Visible(model.SharedInventory, user)).
		Where("tgt_type = ? AND smart IS NULL AND devices IS NOT NULL", model.TargetDevices).Order("id")
	if len(filter.Sources) > 0 {
		query = query.Where("id IN ?", filter.Sources)
	}
	var lists []model.Inventory
	if err := query.Find(&lists).Error; err != nil {
		return found, err
	}
	facts := map[uint]map[string]map[string]any{}
	if len(filter.Facts) > 0 && len(lists) > 0 {
		var statuses []model.DeviceStatus
		ids := make([]uint, len(lists))
		for i, list := range lists {
			ids[i] = list.ID
		}
		if err := database.WithContext(ctx).Select("inventory_id", "host", "facts").
			Where("inventory_id IN ? AND facts IS NOT NULL", ids).Find(&statuses).Error; err != nil {
			return found, err
		}
		for _, status := range statuses {
			if facts[status.InventoryID] == nil {
				facts[status.InventoryID] = map[string]map[string]any{}
			}
			facts[status.InventoryID][status.Host] = status.Facts
		}
	}
	groups := map[string]model.DeviceGroup{}
	slugs := map[string]bool{}
	for _, list := range lists {
		if usable != nil && !usable(list) {
			found.Warnings = append(found.Warnings, fmt.Sprintf("The devices of %s were left out, because unattended runs can't use that list.", list.Name))
			continue
		}
		ancestors := ancestorsOf(list.Devices.Groups)
		matched := []string{}
		for _, device := range list.Devices.Devices {
			if !matches(filter, *list.Devices, device, ancestors, facts[list.ID][device.Name]) {
				continue
			}
			if source, taken := found.Sources[device.Name]; taken {
				found.Warnings = append(found.Warnings, fmt.Sprintf("%s is in more than one list; the one in list %d counts.", device.Name, source))
				continue
			}
			found.Sources[device.Name] = list.ID
			found.List.Devices = append(found.List.Devices, device)
			matched = append(matched, device.Name)
		}
		if len(matched) == 0 {
			continue
		}
		for _, group := range list.Devices.Groups {
			kept, exists := groups[group.Name]
			if exists && !same(kept, group) {
				found.Warnings = append(found.Warnings, fmt.Sprintf("Group %s differs between the lists; the first one counts.", group.Name))
				continue
			}
			groups[group.Name] = group
		}
		slug := slugOf(list, slugs)
		found.List.Groups = append(found.List.Groups, model.DeviceGroup{Name: slug, Variables: list.Devices.Variables})
		for i := len(found.List.Devices) - len(matched); i < len(found.List.Devices); i++ {
			device := &found.List.Devices[i]
			device.Groups = append(slices.Clone(device.Groups), slug)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(groups)) {
		if !slugs[name] {
			found.List.Groups = append(found.List.Groups, groups[name])
		}
	}
	if len(found.List.Devices) > devices.MaxDevices {
		found.List.Devices = found.List.Devices[:devices.MaxDevices]
		found.Warnings = append(found.Warnings, fmt.Sprintf("Only the first %d devices are used.", devices.MaxDevices))
	}
	return found, nil
}

// slugOf names the group of the devices from a list after it, such as list_lobby_displays.
func slugOf(list model.Inventory, taken map[string]bool) string {
	slug := "list_" + strings.Trim(strings.ToLower(slugPart.ReplaceAllString(list.Name, "_")), "_")
	if len(slug) > 200 {
		slug = slug[:200]
	}
	if taken[slug] {
		slug = fmt.Sprintf("%s_%d", slug, list.ID)
	}
	taken[slug] = true
	return slug
}

func same(a, b model.DeviceGroup) bool {
	return fmt.Sprint(a) == fmt.Sprint(b)
}

// ancestorsOf returns, for each group, the groups that contain it directly or not.
func ancestorsOf(groups []model.DeviceGroup) map[string][]string {
	parents := map[string][]string{}
	for _, group := range groups {
		for _, child := range group.Children {
			parents[child] = append(parents[child], group.Name)
		}
	}
	ancestors := map[string][]string{}
	for name := range parents {
		seen := map[string]bool{}
		pending := slices.Clone(parents[name])
		for len(pending) > 0 {
			next := pending[0]
			pending = pending[1:]
			if seen[next] {
				continue
			}
			seen[next] = true
			pending = append(pending, parents[next]...)
		}
		ancestors[name] = slices.Sorted(maps.Keys(seen))
	}
	return ancestors
}

func matches(filter model.SmartFilter, list model.DeviceList, device model.Device, ancestors map[string][]string, facts map[string]any) bool {
	if len(filter.Names) > 0 && !slices.ContainsFunc(filter.Names, func(pattern string) bool { return match(pattern, device.Name) }) {
		return false
	}
	memberOf := map[string]bool{}
	for _, group := range device.Groups {
		memberOf[group] = true
		for _, ancestor := range ancestors[group] {
			memberOf[ancestor] = true
		}
	}
	if len(filter.Groups) > 0 && !slices.ContainsFunc(filter.Groups, func(group string) bool { return memberOf[group] }) {
		return false
	}
	if len(filter.Variables) > 0 {
		variables := effectiveVariables(list, device, memberOf)
		for _, condition := range filter.Variables {
			value, ok := variables[condition.Key]
			if !ok || !match(condition.Value, text(value)) {
				return false
			}
		}
	}
	for _, condition := range filter.Facts {
		value, ok := lookup(facts, condition.Key)
		if !ok || !match(condition.Value, text(value)) {
			return false
		}
	}
	return true
}

// effectiveVariables approximates what Ansible gives the device: the list's, then its groups', then
// its own. Groups that set the same variable win in the order of the list.
func effectiveVariables(list model.DeviceList, device model.Device, memberOf map[string]bool) map[string]any {
	variables := maps.Clone(list.Variables)
	if variables == nil {
		variables = map[string]any{}
	}
	for _, group := range list.Groups {
		if memberOf[group.Name] {
			maps.Copy(variables, group.Variables)
		}
	}
	maps.Copy(variables, device.Variables)
	return variables
}

func lookup(facts map[string]any, key string) (any, bool) {
	var value any = facts
	for part := range strings.SplitSeq(key, ".") {
		fields, ok := value.(map[string]any)
		if !ok {
			return nil, false
		}
		if value, ok = fields[part]; !ok {
			// Ansible names facts with and without the prefix.
			if value, ok = fields["ansible_"+part]; !ok {
				return nil, false
			}
		}
	}
	return value, true
}

func text(value any) string {
	switch value := value.(type) {
	case string:
		return value
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	return fmt.Sprint(value)
}

func match(pattern, value string) bool {
	compiled, err := compile(pattern)
	return err == nil && compiled.MatchString(value)
}
