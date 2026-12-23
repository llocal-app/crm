package app

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

// called is a route as the description has it, from the tool on it: its arguments are in the path, the address or the body.
func called(t kit.Tool, method, at string) map[string]any {
	type obj = map[string]any
	var in schema
	if raw, some := t.Input.(json.RawMessage); some {
		json.Unmarshal(raw, &in)
	}
	op, params := obj{"operationId": t.Name, "summary": t.Title, "description": t.Description}, []obj{}
	body := schema{Type: "object", Properties: obj{}, Required: []string{}}
	read := method == http.MethodGet || method == http.MethodDelete
	for _, is := range in.Properties {
		if is := is.(obj); is["type"] == "binary" {
			read = true
			op["requestBody"] = obj{"required": true, "content": obj{"application/octet-stream": obj{"schema": obj{"type": "string", "format": "binary"}}}}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(in.Properties)) {
		is, needed := in.Properties[name].(obj), slices.Contains(in.Required, name)
		switch inPath := strings.Contains(at, "{"+name+"}"); {
		case is["type"] == "binary":
		case inPath || read:
			params = append(params, obj{"name": name, "in": map[bool]string{true: "path", false: "query"}[inPath], "required": needed || inPath, "description": is["description"], "schema": is})
		default:
			if body.Properties[name] = is; needed {
				body.Required = append(body.Required, name)
			}
		}
	}
	if op["parameters"] = params; len(body.Properties) > 0 {
		op["requestBody"] = obj{"required": true, "content": obj{"application/json": obj{"schema": body}}}
	}
	return op
}

func (a *App) openAPI(v *engine.Viewer, r *http.Request) (any, error) {
	c := a.E.For(v)
	type obj = map[string]any
	ref := func(name string) obj { return obj{"$ref": "#/components/schemas/" + name} }
	text := obj{"type": "string"}
	refusal := obj{"description": "A sentence a person can read, one to a line; X-Fields names the field each line is about.", "content": obj{"text/plain": obj{"schema": text}}}
	answers := func(what obj) obj {
		return obj{"200": obj{"description": "OK", "content": obj{"application/json": obj{"schema": what}}}, "400": refusal, "401": refusal, "403": refusal, "404": refusal, "409": refusal, "429": refusal}
	}
	body := func(what obj) obj {
		return obj{"required": true, "content": obj{"application/json": obj{"schema": what}}}
	}
	param := func(name, in, about string, schema obj) obj {
		return obj{"name": name, "in": in, "required": in == "path", "description": about, "schema": schema}
	}
	id := param("id", "path", "The record's id.", obj{"type": "integer"})
	schemas := obj{}
	paths := obj{
		"/describe": obj{"get": obj{"operationId": "describe", "summary": "The objects, or one object's fields", "parameters": []obj{param("object", "query", "An object's name, for its fields.", text)}, "responses": answers(obj{})}},
		"/search":   obj{"get": obj{"operationId": "search", "summary": "Records of any object whose name or searchable fields have the words", "parameters": []obj{param("q", "query", "The words.", text)}, "responses": answers(obj{})}},
		"/bin":      obj{"get": obj{"operationId": "list_bin", "summary": "What was deleted in the last 30 days", "responses": answers(obj{})}},
		"/bin/{id}/restore": obj{"post": obj{"operationId": "restore", "summary": "Bring a record back from the Recycle Bin", "parameters": []obj{id},
			"responses": obj{"204": obj{"description": "Restored"}, "400": refusal, "404": refusal}}},
	}
	for _, o := range c.Objects {
		if o.Kind != "record" {
			continue
		}
		props, writable := obj{"id": obj{"type": "integer", "readOnly": true}}, obj{}
		var required []string
		for _, f := range o.Fields {
			p := obj{"title": f.Label}
			switch f.Type {
			case "number", "percent":
				p["type"] = "number"
			case "currency":
				p["type"], p["description"] = "integer", "Money, in the currency's smallest unit: 1250 for 12.50."
			case "lookup":
				p["type"], p["description"] = "integer", "The id of the record it points at: a "+f.Lookup+"."
			case "checkbox":
				p["type"] = "boolean"
			case "date":
				p["type"], p["format"] = "string", "date"
			case "datetime":
				p["type"], p["format"] = "string", "date-time"
			case "email":
				p["type"], p["format"] = "string", "email"
			case "rich_text":
				p["type"], p["description"] = "string", "Markdown. With rich_text=document in the address it is read as the document it is kept as."
			case "picklist", "stage":
				p["type"] = "string"
				var values []string
				for _, x := range f.Values {
					if x.Active {
						values = append(values, x.Value)
					}
				}
				if len(values) > 0 {
					p["enum"] = values
				}
			default:
				p["type"] = "string"
			}
			if f.Help != "" {
				p["description"] = f.Help
			}
			readOnly := f.ReadOnly || f.Type == "formula" || f.Type == "rollup" || f.Type == "auto_number"
			if readOnly {
				p["readOnly"] = true
			} else {
				writable[f.Name] = p
				if f.Required {
					required = append(required, f.Name)
				}
			}
			props[f.Name] = p
		}
		schemas[o.Name] = obj{"type": "object", "title": o.Label, "properties": props}
		values := obj{"type": "object", "properties": writable}
		create := obj{"type": "object", "properties": obj{"values": values}, "required": []string{"values"}}
		if len(required) > 0 {
			create["properties"] = obj{"values": obj{"type": "object", "properties": writable, "required": required}}
		}
		base, tags := "/records/"+o.Name, []string{o.Plural}
		paths[base] = obj{
			"get": obj{"operationId": "list_" + o.Name, "summary": "List records", "tags": tags, "parameters": []obj{
				param("fields", "query", "The fields to return, separated by commas.", text),
				param("filter", "query", `A condition, "field op value": "amount > 100000". Repeat it for more.`, text),
				param("q", "query", "Words to look for.", text), param("sort", "query", "Fields to sort by; a leading - is downwards.", text),
				param("after", "query", "The next value of the page before.", text), param("limit", "query", "How many, 200 at most.", obj{"type": "integer"})},
				"responses": answers(obj{"type": "object", "properties": obj{"records": obj{"type": "array", "items": ref(o.Name)}, "next": text}})},
			"post": obj{"operationId": "create_" + o.Name, "summary": "Make a record", "tags": tags, "requestBody": body(create), "responses": answers(ref(o.Name))},
		}
		paths[base+"/upsert"] = obj{"post": obj{"operationId": "upsert_" + o.Name, "summary": "Change the record a key finds, or make one", "tags": tags,
			"requestBody": body(obj{"type": "object", "required": []string{"key", "values"}, "properties": obj{"key": obj{"type": "string", "description": "An email, a unique field, or id."}, "values": values}}),
			"responses":   answers(ref(o.Name))}}
		paths[base+"/bulk"] = obj{"post": obj{"operationId": "bulk_" + o.Name, "summary": "Change or delete up to 200 records, all or none", "tags": tags,
			"requestBody": body(obj{"type": "object", "required": []string{"ids"}, "properties": obj{"ids": obj{"type": "array", "items": obj{"type": "integer"}}, "values": values, "delete": obj{"type": "boolean"}}}),
			"responses":   answers(obj{})}}
		paths[base+"/{id}"] = obj{
			"get":    obj{"operationId": "get_" + o.Name, "summary": "Read a record", "tags": tags, "parameters": []obj{id}, "responses": answers(ref(o.Name))},
			"patch":  obj{"operationId": "update_" + o.Name, "summary": "Change a record", "tags": tags, "parameters": []obj{id}, "requestBody": body(obj{"type": "object", "properties": obj{"values": values, "was": obj{"type": "object"}}}), "responses": answers(ref(o.Name))},
			"delete": obj{"operationId": "delete_" + o.Name, "summary": "Move a record to the Recycle Bin", "tags": tags, "parameters": []obj{id}, "responses": obj{"204": obj{"description": "Deleted"}, "400": refusal, "403": refusal, "404": refusal}},
		}
		paths[base+"/{id}/history"] = obj{"get": obj{"operationId": "history_" + o.Name, "summary": "What happened to a record", "tags": tags, "parameters": []obj{id}, "responses": answers(obj{})}}
		paths[base+"/{id}/related"] = obj{"get": obj{"operationId": "related_" + o.Name, "summary": "The records that look up to a record", "tags": tags, "parameters": []obj{id}, "responses": answers(obj{})}}
	}
	for _, route := range a.machines {
		method, pattern, _ := strings.Cut(route, " ")
		if a.leftOut(pattern) {
			continue
		}
		at := strings.TrimPrefix(pattern, "/api")
		if paths[at] == nil {
			paths[at] = obj{}
		}
		op := called(a.toolOf[route], method, at)
		op["responses"] = answers(obj{})
		paths[at].(obj)[strings.ToLower(method)] = op
	}
	return obj{
		"openapi":    "3.1.0",
		"info":       obj{"title": c.Company.Name + " " + a.Title, "version": "1", "description": "Every route answers as the key's role may. docs/INTEGRATIONS.md, in " + i18n.App.String() + "'s repository, has the webhooks, the limits and examples."},
		"servers":    []obj{{"url": a.E.Address("/api/v1")}},
		"security":   []obj{{"key": []string{}}},
		"paths":      paths,
		"components": obj{"schemas": schemas, "securitySchemes": obj{"key": obj{"type": "http", "scheme": "bearer", "description": "A key from Setup, API and webhooks, Keys."}}},
	}, nil
}
