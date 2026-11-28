function agy --description 'Antigravity CLI with cchost Gemini via a local LiteLLM gateway'
    set -l key (~/.local/bin/claudecode-cchost-api-key-helper); or return
    set -l gateway http://127.0.0.1:4000
    # Header via stdin config keeps the Key out of curl's argv.
    function __agy_gateway_up --no-scope-shadowing
        printf 'header = "Authorization: Bearer %s"\n' $key | curl -sf -m 2 -K - $gateway/v1/models >/dev/null
    end

    if not __agy_gateway_up
        # An old gateway started with a rotated Key rejects the new one.
        pkill -f agy-gateway/config.yaml
        CCHOST_API_KEY=$key LITELLM_MASTER_KEY=$key LITELLM_LOCAL_MODEL_COST_MAP=True \
            nohup litellm --config ~/dotfiles/agy-gateway/config.yaml --host 127.0.0.1 --port 4000 \
            >>~/Library/Logs/agy-gateway.log 2>&1 &
        disown
        for i in (seq 30)
            sleep 1
            __agy_gateway_up; and break
        end
        if not __agy_gateway_up
            echo "agy: LiteLLM gateway did not start, see ~/Library/Logs/agy-gateway.log" >&2
            return 1
        end
    end

    set -l quota_settings
    set -l settings_file ~/.gemini/antigravity-cli/settings.json
    if not string match -qr -- '^--settings(=|$)' $argv
        if not test -e $settings_file; or /usr/bin/jq -e 'type == "object" and (has("statusLine") | not)' $settings_file >/dev/null 2>&1
            set quota_settings --settings '{"statusLine":{"command":"~/dotfiles/agy-gateway/statusline-cchost.sh","stack_with_default":true}}'
        end
    end
    AGY_LLM_GATEWAY_URL=$gateway/v1 AGY_LLM_GATEWAY_WIRE_PROTOCOL=openai AGY_LLM_GATEWAY_API_KEY=$key \
        command agy $quota_settings $argv
end
