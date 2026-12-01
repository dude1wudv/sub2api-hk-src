package service

import (
	"strings"

	"github.com/tidwall/gjson"
)

const CharityResponsesInputTokenLimit = 272_000

// EstimateCharityResponsesInputTokens counts the context visible in the request.
// Upstream-resolved references and opaque model state have no exact local count.
func EstimateCharityResponsesInputTokens(body []byte) (int, error) {
	request := gjson.ParseBytes(body)
	codec, err := openAIInputTokensCodecForModel(request.Get("model").String())
	if err != nil {
		return 0, err
	}

	total := 0
	add := func(value gjson.Result) error {
		if !value.Exists() || value.Type == gjson.Null {
			return nil
		}
		text := value.String()
		if value.Type == gjson.JSON {
			var err error
			text, err = compactOpenAIInputTokensJSON([]byte(value.Raw))
			if err != nil {
				return err
			}
		}
		n, err := codec.Count(text)
		total += n
		return err
	}

	addPart := func(part gjson.Result) error {
		const mediaAllowance = 4_096
		switch part.Get("type").String() {
		case "input_image", "image":
			// A data URL's encoded length does not represent image tokens.
			total += mediaAllowance
		case "input_file", "file":
			total += mediaAllowance + charityOpaqueTokenAllowance(part.Get("file_data").String())
			return add(part.Get("filename"))
		case "input_audio", "audio":
			total += mediaAllowance + charityOpaqueTokenAllowance(part.Get("input_audio.data").String())
		default:
			return add(part)
		}
		return nil
	}

	addItem := func(item gjson.Result) error {
		var countErr error
		total += openAIResponsesInputItemTokenOverhead
		itemType := item.Get("type").String()
		item.ForEach(func(key, value gjson.Result) bool {
			switch key.String() {
			case "encrypted_content":
				switch itemType {
				case "reasoning", "compaction", "compaction_summary":
					total += charityOpaqueTokenAllowance(value.String())
					return true
				}
			case "content", "output":
				if value.IsArray() {
					value.ForEach(func(_, part gjson.Result) bool {
						total += openAIResponsesContentPartOverhead
						countErr = addPart(part)
						return countErr == nil && total <= CharityResponsesInputTokenLimit
					})
					return countErr == nil && total <= CharityResponsesInputTokenLimit
				}
			}
			countErr = add(value)
			return countErr == nil && total <= CharityResponsesInputTokenLimit
		})
		return countErr
	}

	// Visit repeated keys too. An upstream JSON decoder may read a different
	// occurrence than Get, so count each supplied input rather than the first.
	request.ForEach(func(key, value gjson.Result) bool {
		switch key.String() {
		case "instructions", "tools", "tool_choice", "text":
			err = add(value)
		case "prompt":
			value.Get("variables").ForEach(func(_, part gjson.Result) bool {
				err = addPart(part)
				return err == nil && total <= CharityResponsesInputTokenLimit
			})
		case "input":
			if value.IsArray() {
				value.ForEach(func(_, item gjson.Result) bool {
					err = addItem(item)
					return err == nil && total <= CharityResponsesInputTokenLimit
				})
			} else {
				err = add(value)
			}
		}
		return err == nil && total <= CharityResponsesInputTokenLimit
	})
	return total, err
}

// The compacted tokens are server-side state. Charge a size-based allowance
// for the opaque envelope without tokenizing its ciphertext or base64.
func charityOpaqueTokenAllowance(encoded string) int {
	if encoded == "" {
		return 0
	}
	if strings.HasPrefix(encoded, "data:") {
		if _, data, ok := strings.Cut(encoded, ","); ok {
			encoded = data
		}
	}
	const encodedBytesPerEstimatedToken = 16
	return (len(encoded) + encodedBytesPerEstimatedToken - 1) / encodedBytesPerEstimatedToken
}
