#!/usr/bin/env bash
set -euo pipefail

# 计划必须是 rules 的字符串输出；只有明确不跑的作业才允许 skipped。
jq -Rse '
  def result($job): .[$job] | if type == "object" then .result else null end;
  def require_result($job; $expected):
    result($job) as $actual
    | if $actual == $expected then empty
      elif $actual == null then "\($job)：缺少作业结果，预期 \($expected)"
      else "\($job)：预期 \($expected)，实际 \($actual | @json)"
      end;
  def check_plan:
    .rules.outputs as $plan
    | if ($plan | type) != "object" then "rules.outputs：缺少检查计划对象"
      else
        ("go", "web", "cover", "image", "vulnerabilities") as $job
        | if $plan[$job] == "true" then require_result($job; "success")
          elif $plan[$job] == "false" then require_result($job; "skipped")
          else "rules.outputs.\($job)：必须是字符串 true 或 false"
          end
      end;

  (try fromjson catch error("NEEDS 不是有效的 JSON：\(. | @json)"))
  | if type != "object" then error("NEEDS 必须是 JSON 对象") else . end
  | [require_result("rules"; "success"), (if result("rules") == "success" then check_plan else empty end)]
  | if length == 0 then true else error(join("\n")) end
' > /dev/null <<< "${NEEDS-}"
