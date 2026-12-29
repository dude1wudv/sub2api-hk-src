package apicompat

import (
	"strconv"
	"strings"
)

// RenameDuplicateResponsesCallIDs deterministically renames repeated tool-call
// IDs (2nd, 3rd, ... occurrences) and their paired outputs by appending a
// collision-free suffix (_dup2, _dup3, ...), preserving the 1st occurrence and
// every item intact without dropping history.
//
// When no duplicate call_id exists, it returns (input, false) untouched so
// callers keep byte-identical payloads and prompt KV cache prefixes.
func RenameDuplicateResponsesCallIDs(input any) (any, bool) {
	items, ok := input.([]any)
	if !ok || len(items) == 0 {
		return input, false
	}
	var hits []trackedCall
	var seq int
	usedIDs := make(map[string]struct{})
	collectTrackedCalls(items, &hits, &seq, usedIDs)
	if len(hits) <= 1 {
		return input, false
	}
	renames := planCallRenames(hits, usedIDs)
	if len(renames) == 0 {
		return input, false
	}
	var walkSeq int
	out, changed := applyTrackedCallRenames(items, renames, &walkSeq)
	if !changed {
		return input, false
	}
	return out, true
}

type callRenameTarget struct {
	origID string
	newID  string
}

type callIDOccurrenceGroup struct {
	items     []trackedCall
	callCount int
	outCount  int
}

func planCallRenames(hits []trackedCall, usedIDs map[string]struct{}) map[int]callRenameTarget {
	groups := make(map[string]*callIDOccurrenceGroup, len(hits))
	order := make([]string, 0, len(hits))
	hasDup := false
	for _, hit := range hits {
		g := groups[hit.callID]
		if g == nil {
			g = &callIDOccurrenceGroup{}
			groups[hit.callID] = g
			order = append(order, hit.callID)
		}
		g.items = append(g.items, hit)
		if hit.slot == "output" {
			g.outCount++
			if g.outCount > 1 {
				hasDup = true
			}
		} else {
			g.callCount++
			if g.callCount > 1 {
				hasDup = true
			}
		}
	}
	if !hasDup {
		return nil
	}

	renames := make(map[int]callRenameTarget)
	for _, origID := range order {
		g := groups[origID]
		if g.callCount <= 1 && g.outCount <= 1 {
			continue
		}
		firstUsed := false
		suffix := 2
		allocID := func() string {
			if !firstUsed {
				firstUsed = true
				return origID
			}
			for {
				candidate := origID + "_dup" + strconv.Itoa(suffix)
				suffix++
				if _, exists := usedIDs[candidate]; !exists {
					usedIDs[candidate] = struct{}{}
					return candidate
				}
			}
		}
		// Pair outputs to pending calls in appearance-order FIFO so an orphaned
		// leading output cannot steal a subsequent valid call's pairing.
		pendingCalls := make([]string, 0, g.callCount)
		for _, hit := range g.items {
			var assigned string
			if hit.slot == "output" {
				if len(pendingCalls) > 0 {
					assigned = pendingCalls[0]
					pendingCalls = pendingCalls[1:]
				} else {
					assigned = allocID()
				}
			} else {
				assigned = allocID()
				pendingCalls = append(pendingCalls, assigned)
			}
			if assigned != origID {
				renames[hit.seq] = callRenameTarget{origID: origID, newID: assigned}
			}
		}
	}
	return renames
}

func applyTrackedCallRenames(items []any, renames map[int]callRenameTarget, seq *int) ([]any, bool) {
	changed := false
	var out []any
	ensureOut := func(idx int) {
		if out != nil {
			return
		}
		out = make([]any, len(items))
		copy(out, items[:idx])
	}
	for i, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			if child, ok := raw.([]any); ok {
				next, did := applyTrackedCallRenames(child, renames, seq)
				if did {
					ensureOut(i)
					out[i] = next
					changed = true
					continue
				}
			}
			if out != nil {
				out[i] = raw
			}
			continue
		}

		itemSeq := 0
		if _, _, tracked := responsesCallIDSlot(item); tracked {
			*seq++
			itemSeq = *seq
		}
		plan, renameItem := renames[itemSeq]

		var nextContent []any
		contentChanged := false
		if content, ok := item["content"].([]any); ok {
			nextContent, contentChanged = applyTrackedCallRenames(content, renames, seq)
		}

		if !renameItem && !contentChanged {
			if out != nil {
				out[i] = raw
			}
			continue
		}

		cloned := make(map[string]any, len(item))
		for k, v := range item {
			cloned[k] = v
		}
		if renameItem {
			if strings.TrimSpace(stringValue(cloned["call_id"])) != "" {
				cloned["call_id"] = plan.newID
			}
			if strings.TrimSpace(stringValue(cloned["id"])) == plan.origID {
				cloned["id"] = plan.newID
			}
		}
		if contentChanged {
			cloned["content"] = nextContent
		}
		ensureOut(i)
		out[i] = cloned
		changed = true
	}
	if !changed {
		return items, false
	}
	return out, true
}

type trackedCall struct {
	seq    int
	callID string
	slot   string
}

func collectTrackedCalls(items []any, hits *[]trackedCall, seq *int, usedIDs map[string]struct{}) {
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			if child, ok := raw.([]any); ok {
				collectTrackedCalls(child, hits, seq, usedIDs)
			}
			continue
		}
		for _, field := range []string{"id", "call_id"} {
			if id := strings.TrimSpace(stringValue(item[field])); id != "" {
				usedIDs[id] = struct{}{}
			}
		}
		if callID, slot, tracked := responsesCallIDSlot(item); tracked {
			*seq++
			*hits = append(*hits, trackedCall{seq: *seq, callID: callID, slot: slot})
		}
		if content, ok := item["content"].([]any); ok {
			collectTrackedCalls(content, hits, seq, usedIDs)
		}
	}
}

func responsesCallIDSlot(item map[string]any) (callID, slot string, ok bool) {
	itemType := strings.TrimSpace(stringValue(item["type"]))
	if !strings.HasSuffix(itemType, "_call") && !strings.HasSuffix(itemType, "_call_output") {
		return "", "", false
	}
	callID = strings.TrimSpace(stringValue(item["call_id"]))
	if callID == "" {
		// Codex sometimes stores the call id in id and omits call_id.
		itemID := strings.TrimSpace(stringValue(item["id"]))
		if strings.HasPrefix(itemID, "call_") {
			callID = itemID
		}
	}
	if callID == "" {
		return "", "", false
	}
	if strings.HasSuffix(itemType, "_output") {
		return callID, "output", true
	}
	return callID, "call", true
}
