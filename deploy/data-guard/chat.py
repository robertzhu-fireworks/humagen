"""Read the text-bearing subset of each chat API. Unknown wire formats stop here."""
import json
import re
from urllib.parse import urlsplit


def reject():
    raise ValueError("unsupported chat payload")


def unique(pairs):
    obj = {}
    for key, value in pairs:
        if key in obj:
            reject()
        obj[key] = value
    return obj


def fields(obj, allowed):
    if not isinstance(obj, dict) or not obj.keys() <= allowed:
        reject()


def array(value):
    if not isinstance(value, list):
        reject()
    return value


def cache_policy(obj):
    if "cache_control" in obj and obj["cache_control"] not in (
        {"type": "ephemeral"}, {"type": "ephemeral", "ttl": "5m"}, {"type": "ephemeral", "ttl": "1h"}
    ):
        reject()


def blocks(value, fragments):
    if isinstance(value, str):
        fragments.append(value)
        return
    for part in array(value):
        fields(part, {"type", "text", "cache_control"})
        if part.get("type") not in ("text", "input_text", "output_text") or not isinstance(part.get("text"), str):
            reject()
        fragments.append(part["text"])
        cache_policy(part)


def messages(value, fragments):
    for msg in array(value):
        fields(msg, {"role", "type", "content", "tool_call_id", "name"})
        if msg.get("role") not in ("system", "developer", "user", "assistant", "tool") or msg.get("type", "message") != "message":
            reject()
        blocks(msg.get("content"), fragments)


def function_schema(fn, schema_field):
    fields(fn, {"name", "description", schema_field, "strict", "type", "cache_control"})
    if not isinstance(fn.get("name"), str) or not isinstance(fn.get(schema_field), dict):
        reject()
    cache_policy(fn)


def chat_texts(destination, document):
    if not isinstance(document, str):
        reject()
    root = json.loads(document, object_pairs_hook=unique, parse_int=str, parse_float=str, parse_constant=lambda _: reject())
    fragments = []
    path = urlsplit(destination).path
    common = {"model", "stream", "temperature", "top_p", "max_tokens"}
    if path.endswith(("/chat/completions", "/responses", "/messages")):
        chat = path.endswith("/chat/completions")
        responses = path.endswith("/responses")
        extra = {"messages", "stream_options", "tools", "max_completion_tokens", "parallel_tool_calls"} if chat else (
            {"input", "instructions", "include", "tools", "max_output_tokens", "store", "parallel_tool_calls"} if responses else
            {"messages", "system", "tools", "top_k"})
        fields(root, common | extra)
        if "include" in root and root["include"] != ["reasoning.encrypted_content"]:
            reject()
        if responses and isinstance(root.get("input"), str):
            fragments.append(root["input"])
        else:
            messages(root.get("input" if responses else "messages"), fragments)
        if "instructions" in root:
            if not isinstance(root["instructions"], str):
                reject()
            fragments.append(root["instructions"])
        if "system" in root:
            blocks(root["system"], fragments)
        for tool in array(root.get("tools", [])):
            if chat:
                fields(tool, {"type", "function"})
                if tool.get("type") != "function":
                    reject()
                function_schema(tool.get("function"), "parameters")
            elif responses:
                if tool.get("type") != "function":
                    reject()
                function_schema(tool, "parameters")
            else:
                if "type" in tool:
                    reject()
                function_schema(tool, "input_schema")
        if responses and root.get("store") is not False:
            reject()
    elif path.endswith(":streamGenerateContent"):
        fields(root, {"contents", "systemInstruction", "generationConfig", "tools"})
        content = list(array(root.get("contents")))
        if "systemInstruction" in root:
            content.append(root["systemInstruction"])
        for msg in content:
            fields(msg, {"role", "parts"})
            for part in array(msg.get("parts")):
                fields(part, {"text"})
                if not isinstance(part.get("text"), str):
                    reject()
                fragments.append(part["text"])
        fields(root.get("generationConfig", {}), {"temperature", "topP", "topK", "maxOutputTokens"})
        for tool in array(root.get("tools", [])):
            fields(tool, {"functionDeclarations"})
            for fn in array(tool.get("functionDeclarations")):
                function_schema(fn, "parameters")
    else:
        reject()

    # Include dynamic property names, descriptions, numeric arguments, and
    # decoded string values. Never inspect a truncated prefix.
    texts = []
    def collect(value, depth):
        if depth > 24:
            reject()
        if isinstance(value, dict):
            for key, item in value.items():
                # The public SDK model identifier contains a person's name.
                # Never apply this exception to content or nested fields.
                if depth == 0 and key == "model" and item == "claude-sonnet-4-6":
                    continue
                # Fixed wire roles carry no caller data. The detector flags
                # the isolated role label "user" as a secret.
                if key == "role" and isinstance(item, str) and item in ("user", "assistant", "system", "developer", "tool", "model"):
                    continue
                collect(key, depth + 1)
                collect(item, depth + 1)
        elif isinstance(value, list):
            for item in value:
                collect(item, depth + 1)
        elif isinstance(value, str):
            if re.search(r"data:[^\s,]{0,128};base64,|[A-Za-z0-9+/_=-]{96,}", value, re.I):
                reject()
            texts.append(value)
            # Tool results can contain a second JSON document as text.
            if value.lstrip().startswith(("{", "[")):
                collect(json.loads(value, object_pairs_hook=unique, parse_int=str, parse_float=str, parse_constant=lambda _: reject()), depth + 1)
        elif type(value) in (int, float):
            texts.append(str(value))
        if len(texts) > 64:
            reject()
    collect(root, 0)
    if len(fragments) > 1:
        texts.extend(("".join(fragments), " ".join(fragments)))
    return texts
