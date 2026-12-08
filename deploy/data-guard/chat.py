"""Read the text-bearing subset of each chat API. Unknown wire formats stop here."""
import json
import re
from urllib.parse import urlsplit


# Tool declarations and approved result histories contain many short fields.
# The detector checks each field and still bounds the combined token budget.
MAX_CHAT_TEXTS = 1024

# These exact public identifiers can resemble a person's name to the detector.
PUBLIC_ANTHROPIC_MODELS = ("claude-sonnet-4-6", "claude-sonnet-5-5")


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


class JSONNumber(str):
    """Keep the original token for inspection without treating it as a wire string."""


def read_json(value):
    return json.loads(value, object_pairs_hook=unique, parse_int=JSONNumber, parse_float=JSONNumber, parse_constant=lambda _: reject())


def required_strings(obj, *names):
    if any(type(obj.get(name)) is not str or not obj[name] for name in names):
        reject()


def function_arguments(obj):
    required_strings(obj, "name", "arguments")
    decoded = read_json(obj["arguments"])
    if decoded is not None and not isinstance(decoded, dict):
        reject()


def cache_policy(obj):
    if "cache_control" in obj and obj["cache_control"] not in (
        {"type": "ephemeral"}, {"type": "ephemeral", "ttl": "5m"}, {"type": "ephemeral", "ttl": "1h"}
    ):
        reject()


def blocks(value, fragments):
    if type(value) is str:
        fragments.append(value)
        return
    for part in array(value):
        text_block(part, fragments)


def text_block(part, fragments):
    fields(part, {"type", "text", "cache_control"})
    if part.get("type") not in ("text", "input_text", "output_text") or type(part.get("text")) is not str:
        reject()
    fragments.append(part["text"])
    cache_policy(part)


def messages(value, fragments, *, chat=False, responses=False):
    for msg in array(value):
        if responses and isinstance(msg, dict):
            if msg.get("type") == "function_call":
                fields(msg, {"type", "call_id", "name", "arguments"})
                required_strings(msg, "call_id")
                function_arguments(msg)
                continue
            if msg.get("type") == "function_call_output":
                fields(msg, {"type", "call_id", "output"})
                required_strings(msg, "call_id")
                if type(msg.get("output")) is not str:
                    reject()
                fragments.append(msg["output"])
                continue
        allowed = {"role", "type", "content", "tool_call_id", "name"}
        fields(msg, allowed | {"tool_calls"} if chat else allowed)
        if msg.get("role") not in ("system", "developer", "user", "assistant", "tool") or msg.get("type", "message") != "message":
            reject()
        if chat and "tool_calls" in msg:
            if msg["role"] != "assistant" or not array(msg["tool_calls"]):
                reject()
            for call in msg["tool_calls"]:
                fields(call, {"id", "type", "function"})
                required_strings(call, "id")
                if call.get("type") != "function":
                    reject()
                fn = call.get("function")
                fields(fn, {"name", "arguments"})
                function_arguments(fn)
            if msg.get("content") is None:
                continue
        if chat or responses:
            blocks(msg.get("content"), fragments)
        else:
            anthropic_content(msg.get("content"), msg["role"], fragments)


def anthropic_content(value, role, fragments):
    if type(value) is str:
        fragments.append(value)
        return
    for part in array(value):
        if isinstance(part, dict) and role == "assistant" and part.get("type") == "tool_use":
            fields(part, {"type", "id", "name", "input", "cache_control"})
            required_strings(part, "id", "name")
            if not isinstance(part.get("input"), dict):
                reject()
            cache_policy(part)
        elif isinstance(part, dict) and role == "user" and part.get("type") == "tool_result":
            fields(part, {"type", "tool_use_id", "content", "is_error", "cache_control"})
            required_strings(part, "tool_use_id")
            if "is_error" in part and not isinstance(part["is_error"], bool):
                reject()
            blocks(part.get("content"), fragments)
            cache_policy(part)
        else:
            text_block(part, fragments)


def google_content(msg, fragments, *, tools=True):
    fields(msg, {"role", "parts"})
    for part in array(msg.get("parts")):
        if tools and msg.get("role") == "model" and isinstance(part, dict) and "functionCall" in part:
            fields(part, {"functionCall"})
            call = part["functionCall"]
            fields(call, {"name", "args"})
            required_strings(call, "name")
            if "args" in call and not isinstance(call["args"], dict):
                reject()
        elif tools and msg.get("role") == "user" and isinstance(part, dict) and "functionResponse" in part:
            fields(part, {"functionResponse"})
            result = part["functionResponse"]
            fields(result, {"name", "response"})
            required_strings(result, "name")
            response = result.get("response")
            if not isinstance(response, dict):
                reject()
            for key in ("result", "error"):
                if isinstance(response.get(key), str):
                    fragments.append(response[key])
        else:
            fields(part, {"text"})
            if type(part.get("text")) is not str:
                reject()
            fragments.append(part["text"])


def function_schema(fn, schema_field, *, anthropic=False):
    allowed = {"name", "description", schema_field, "strict", "type", "cache_control"}
    if anthropic:
        allowed.add("eager_input_streaming")
    fields(fn, allowed)
    if not isinstance(fn.get("name"), str) or not isinstance(fn.get(schema_field), dict):
        reject()
    if "eager_input_streaming" in fn and not isinstance(fn["eager_input_streaming"], bool):
        reject()
    cache_policy(fn)


def adaptive_thinking(root):
    if "thinking" in root:
        config = root["thinking"]
        fields(config, {"type", "display"})
        if config.get("type") != "adaptive" or config.get("display", "summarized") != "summarized":
            reject()
    if "output_config" in root:
        config = root["output_config"]
        fields(config, {"effort"})
        if config.get("effort") not in ("low", "medium", "high", "xhigh", "max"):
            reject()


def chat_texts(destination, document):
    if not isinstance(document, str):
        reject()
    root = read_json(document)
    fragments = []
    path = urlsplit(destination).path
    common = {"model", "stream", "temperature", "top_p", "max_tokens"}
    if path.endswith(("/chat/completions", "/responses", "/messages")):
        chat = path.endswith("/chat/completions")
        responses = path.endswith("/responses")
        extra = {"messages", "stream_options", "tools", "max_completion_tokens", "parallel_tool_calls"} if chat else (
            {"input", "instructions", "include", "tools", "max_output_tokens", "store", "parallel_tool_calls"} if responses else
            {"messages", "system", "tools", "top_k", "thinking", "output_config"})
        fields(root, common | extra)
        if not chat and not responses:
            adaptive_thinking(root)
        if "include" in root and root["include"] != ["reasoning.encrypted_content"]:
            reject()
        if responses and isinstance(root.get("input"), str):
            fragments.append(root["input"])
        else:
            messages(root.get("input" if responses else "messages"), fragments, chat=chat, responses=responses)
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
                function_schema(tool, "input_schema", anthropic=True)
        if responses and root.get("store") is not False:
            reject()
    elif path.endswith(":streamGenerateContent"):
        fields(root, {"contents", "systemInstruction", "generationConfig", "tools"})
        for msg in array(root.get("contents")):
            google_content(msg, fragments)
        if "systemInstruction" in root:
            google_content(root["systemInstruction"], fragments, tools=False)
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
                # The Anthropic model field selects a public model.
                # Apply the match only to this field, preserving content checks.
                if depth == 0 and path.endswith("/messages") and key == "model" and item in PUBLIC_ANTHROPIC_MODELS:
                    continue
                # Anthropic's validated output control is an effort enum.
                # The detector can mistake the fixed key for a person's name.
                if depth == 0 and path.endswith("/messages") and key == "output_config":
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
                collect(read_json(value), depth + 1)
        elif type(value) in (int, float):
            texts.append(str(value))
        if len(texts) > MAX_CHAT_TEXTS:
            reject()
    collect(root, 0)
    if len(fragments) > 1:
        texts.extend(("".join(fragments), " ".join(fragments)))
    if len(texts) > MAX_CHAT_TEXTS:
        reject()
    return texts
