# Metal Dogs templates (G2 v1)

Declarative YAML definitions loaded into `metaldogs_templates` as **draft** via
`metaldogs:templates load`. See [`docs/runbooks/template-publishing.md`](../../../docs/runbooks/template-publishing.md).

Spike set (G1 quality gate / eval):

| File | Pose / stress |
| --- | --- |
| `head-front-blackmetal.yaml` | head front |
| `head-angle-thrash.yaml` | head angle |
| `profile-deathmetal.yaml` | full-body profile |
| `long-name-polish.yaml` | long Polish name typography |
| `short-name-punk.yaml` | short name typography |

Each file has two prompts, `prompt_instructions.white` (white artwork for the black tee) and `prompt_instructions.black` (black artwork for the white tee), and two editable texts: `dog_name` (`role: top_name`) and `bottom_title` (`role: bottom_title`, `max_length` 30, `allow_custom: true`, 4 predefined Polish titles). Titles use the `latin_polish` charset: letters, digits, spaces and hyphens, no punctuation. They are drafts; the owner may edit them. Rules: [`domain-model.md`](../../../docs/architecture/domain-model.md) (Template).

`validate` does not query, but it opens the configured DSN (`RequiresDB`). `./app metaldogs:eval` is dispatched on the process CLI and does not open a DSN. The rejection in [CR-22](../../../docs/cr-rounds/CR-22-mig2-pluginsdk-group-a.md) is superseded by [CR-23](../../../docs/cr-rounds/CR-23-upg5-pin-ad14bd3a.md).

```bash
./app metaldogs:templates validate -file plugins/metaldogs/templates/head-front-blackmetal.yaml
./app metaldogs:eval \
  -template plugins/metaldogs/templates/head-front-blackmetal.yaml \
  -photos /path/to/photos -out /tmp/md-eval -provider fake \
  -dog-name Burek          # add -ink black for the white-tee prompt
```
