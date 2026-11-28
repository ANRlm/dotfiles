import copy
import json

from litellm.integrations.custom_logger import CustomLogger


class CchostEffort(CustomLogger):
    async def async_pre_call_hook(self, user_api_key_dict, cache, data, call_type):
        from litellm.proxy.proxy_server import llm_router

        names = set(llm_router.get_model_names())
        model = data.get("model")
        effort = data.pop("reasoning_effort", None)
        if model in names:
            return data

        candidates = [f"{model}-{effort}"] if effort else [f"{model}-xhigh", f"{model}-low"]
        for candidate in candidates:
            if candidate in names:
                data["model"] = candidate
                break
        return data

    async def async_post_call_streaming_iterator_hook(self, user_api_key_dict, response, request_data):
        """Fill AGY's required command summary when Gemini omits it."""
        buffered = []
        buffering_tool_call = False

        async for chunk in response:
            if not buffering_tool_call and self._starts_run_command(chunk):
                buffering_tool_call = True

            if buffering_tool_call:
                buffered.append(chunk)
                if self._finishes_tool_call(chunk):
                    for repaired_chunk in self._repair_tool_chunks(buffered):
                        yield repaired_chunk
                    buffered.clear()
                    buffering_tool_call = False
            else:
                yield chunk

        if buffered:
            for repaired_chunk in self._repair_tool_chunks(buffered):
                yield repaired_chunk

    @staticmethod
    def _tool_calls(chunk):
        for choice in getattr(chunk, "choices", ()) or ():
            delta = getattr(choice, "delta", None)
            for call in getattr(delta, "tool_calls", ()) or ():
                yield call

    @classmethod
    def _starts_run_command(cls, chunk):
        return any(
            getattr(getattr(call, "function", None), "name", None) == "run_command"
            for call in cls._tool_calls(chunk)
        )

    @staticmethod
    def _finishes_tool_call(chunk):
        return any(
            getattr(choice, "finish_reason", None) == "tool_calls"
            for choice in getattr(chunk, "choices", ()) or ()
        )

    @classmethod
    def _repair_tool_chunks(cls, chunks):
        repaired = [copy.deepcopy(chunk) for chunk in chunks]
        calls_by_index = {}
        for chunk_index, chunk in enumerate(repaired):
            for call in cls._tool_calls(chunk):
                index = getattr(call, "index", 0)
                function = getattr(call, "function", None)
                if function is None:
                    continue
                name = getattr(function, "name", None)
                arguments = getattr(function, "arguments", None) or ""
                entry = calls_by_index.setdefault(index, {"name": None, "parts": []})
                entry["name"] = name or entry["name"]
                if arguments:
                    entry["parts"].append((chunk_index, call, arguments))

        for entry in calls_by_index.values():
            if entry["name"] != "run_command" or not entry["parts"]:
                continue
            try:
                arguments = json.loads("".join(part for _, _, part in entry["parts"]))
            except (TypeError, ValueError):
                continue
            summary = arguments.get("toolSummary") if isinstance(arguments, dict) else None
            if not isinstance(arguments, dict) or isinstance(summary, str) and summary.strip():
                continue

            command = str(arguments.get("CommandLine", "")).strip()
            arguments["toolSummary"] = f"Run command: {command}" if command else "Run the requested shell command"
            encoded = json.dumps(arguments, ensure_ascii=False, separators=(",", ":"))
            _, first_call, _ = entry["parts"][0]
            first_call.function.arguments = encoded
            for _, call, _ in entry["parts"][1:]:
                call.function.arguments = ""

        return repaired


handler = CchostEffort()
