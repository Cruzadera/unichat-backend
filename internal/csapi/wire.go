package csapi

import (
	"encoding/json"

	"maunium.net/go/mautrix/bridgev2"
)

// mautrix describes login texts as localizable objects and select options as value/label pairs. This API sends
// plain strings and option values, as mautrix's own v3 provisioning API does; these types shadow only those
// fields, so the rest follows upstream.

// LoginFlows are the ways to log in to a network.
type LoginFlows []bridgev2.LoginFlow

type wireLoginFlow struct {
	bridgev2.LoginFlow
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (flows LoginFlows) MarshalJSON() ([]byte, error) {
	out := make([]wireLoginFlow, len(flows))
	for i, flow := range flows {
		out[i] = wireLoginFlow{LoginFlow: flow, Name: flow.Name.Text, Description: flow.Description.Text}
	}
	return json.Marshal(out)
}

type wireLoginStep struct {
	*bridgev2.LoginStep
	Instructions    string                `json:"instructions"`
	UserInputParams *wireLoginInputParams `json:"user_input,omitempty"`
}

type wireLoginInputParams struct {
	*bridgev2.LoginUserInputParams
	Fields []wireLoginInputField `json:"fields"`
}

type wireLoginInputField struct {
	*bridgev2.LoginInputDataField
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Placeholder string   `json:"placeholder,omitempty"`
	Options     []string `json:"options,omitempty"`
}

func (s LoginStep) MarshalJSON() ([]byte, error) {
	type plain LoginStep // without this method, to avoid recursing
	return json.Marshal(struct {
		plain
		Step *wireLoginStep `json:"step"`
	}{plain(s), toWireLoginStep(s.Step)})
}

func toWireLoginStep(step *bridgev2.LoginStep) *wireLoginStep {
	if step == nil {
		return nil
	}
	out := &wireLoginStep{LoginStep: step, Instructions: step.Instructions.Text}
	if params := step.UserInputParams; params != nil {
		fields := make([]wireLoginInputField, len(params.Fields))
		for i := range params.Fields {
			field := &params.Fields[i]
			var options []string
			for _, option := range field.Options {
				options = append(options, option.Value)
			}
			fields[i] = wireLoginInputField{
				LoginInputDataField: field,
				Name:                field.Name.Text,
				Description:         field.Description.Text,
				Placeholder:         field.Placeholder.Text,
				Options:             options,
			}
		}
		out.UserInputParams = &wireLoginInputParams{LoginUserInputParams: params, Fields: fields}
	}
	return out
}
