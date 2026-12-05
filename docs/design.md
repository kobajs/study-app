# Study App — design e decisões

## 1. Problema e visão
O usuário tem materiais e links de onde estudar, mas na hora não sabe o que estudar. O app resolve isso: no tempo livre, ele escolhe um modo e o app entrega o próximo item da pool, respeitando dependências e misturando assuntos (interleaving).

Áreas iniciais (trilha "Senior SWE"): revisar frontend, aprofundar backend, sistemas distribuídos, system design, Leetcode/estruturas de dados, infra (network, containers/Kubernetes), serviços cloud, IA em apps de produção, workflows e agentes de IA. Referências: *Cracking the Coding Interview*, *System Design Interview*, *Designing Data-Intensive Applications*.

O app é genérico (qualquer trilha textual), não específico para entrevista. A lista de conceitos é construída de forma incremental.

## 2. Modos (estilo WaniKani)
### Lição — conteúdo novo
- O usuário escolhe a categoria: `video` (trem, jogando), `reading` ou `practice` (Leetcode, system design, projeto). O tempo disponível é opcional.
- A unidade sorteada é o **conceito**; o app entrega **um recurso principal** desse conceito da categoria pedida.
- Ao terminar: botão "concluí" + 1–2 perguntas rápidas sobre o **conceito** (não sobre o recurso específico; ex.: "por que replicar dados?", e não "o que o autor disse no minuto 12"). Se acertar, o conceito vai para `learning` e entra no FSRS.
- Os outros recursos do conceito ficam de reserva para quando o usuário for mal no review (o app sugere um formato diferente).

### Review — o que venceu
- Fila embaralhada: conceitos vencidos (uma pergunta por conceito) + flashcards vencidos. O usuário para quando quiser.
- Zerou a fila → não há nada até o próximo vencimento (1 dia, 3 dias, 1 semana…).
- Flashcard: vira o cartão e se autoavalia (`again | hard | good | easy`).
- Pergunta de conceito: quiz em `single | multi | text`.

## 3. Estágios do conceito
`locked → available → learning → firm → mastered → done`

| Estágio | Significado |
|---|---|
| locked | Algum pré-requisito não foi cumprido |
| available | Liberado para lição |
| learning | Fez a lição; intervalos curtos |
| firm | Aguentou alguns intervalos (ex.: estabilidade ≥ 7 dias); **destrava dependentes hard** |
| mastered | Intervalos de meses |
| done | Sai da revisão |

- Acertar sobe o estágio e aumenta o intervalo; errar faz o conceito cair. Abaixo de `firm` → recomendação de recurso alternativo (v1).
- **Nível da pergunta acompanha o estágio:** `learning` → recall/definição; `firm` → trade-off; `mastered` → cenário.
- **Formato acompanha o estágio:** select nos iniciais (correção determinística), texto livre nos altos (v1).

## 4. Dependências e desbloqueio
- `hard`: exige o pré-requisito em `firm` ou acima.
- `soft`: exige só a lição feita (`learning` ou acima).
- O grafo tende a ser largo (várias áreas em paralelo), então quase sempre há algum ramo liberado.
- **Modo maratona** (fim de semana, v1): libera até `marathon_depth` níveis além da fronteira; os conceitos liberados assim ficam `provisional = true` até chegarem a `firm`.
- **Controle de carga:** em vez de um limite fixo de lições por dia, lições novas ficam bloqueadas quando a fila de review passa de `review_queue_limit` (exceto na maratona).

## 5. Perguntas e correção
- Perguntas são sobre o conceito e valem para qualquer material dele.
- `single`/`multi`: `correct_options`, correção determinística.
- `text` (v1): `reference_answer` + `rubric` com pontos-chave (ex.: "menciona lag de replicação", "explica o trade-off de consistência"). A IA compara com a rubrica, devolve nota + feedback curto, e a nota vira o rating do FSRS. Botão "contestar" (`disputed`, `override_score`).
- Flashcards (v1) vêm de três fontes: usuário, IA ou erros no quiz (sugeridos ao fim do review; o usuário aceita ou não).

## 6. Dois FSRS separados
- **Por conceito:** alimentado pelas notas do quiz; decide quando o conceito volta e em que estágio está.
- **Por flashcard:** memorização de fatos soltos.
- Não se misturam na conta. No MVP, flashcards não afetam o estágio do conceito.

## 7. Algoritmo de seleção da lição
```go
func PickLesson(category Kind, minutes *int, marathon bool) (*LessonPick, error) {
    if !marathon && ReviewQueueSize() > settings.ReviewQueueLimit {
        return nil, ErrReviewFirst
    }
    available := Frontier()
    if marathon {
        available = append(available, ExpandFrontier(available, settings.MarathonDepth)...)
    }
    cands := Candidates(available, category, minutes) // recursos primary da categoria, não concluídos, cabendo no tempo (+20% de folga)
    if len(cands) == 0 {
        // tenta as outras categorias com o mesmo tempo
        if alts := OtherCategoriesWithCandidates(available, category, minutes); len(alts) > 0 {
            return nil, SuggestCategories(alts) // "Nada de vídeo em 10 min. Tem 3 leituras e 1 prática."
        }
        if ReviewQueueSize() > 0 {
            return nil, SuggestReview()
        }
        return nil, ErrNothingToStudy
    }
    for i := range cands {
        cands[i].Score = Score(cands[i])
    }
    return WeightedPick(TopK(cands, 5)), nil // softmax com temperatura
}

func Score(c Cand) float64 {
    s := 0.0
    s += w.Area       * AreaWeight(c.Concept.AreaID)
    s += w.Unlock     * UnlockValue(c.Concept)           // descendentes transitivos / máximo do grafo
    s += w.InProgress * boolF(c.CR.Progress == InProgress)
    s -= w.RecentArea * RecentAreaPenalty(c.Concept.AreaID) // 1.0 última sessão, 0.5 penúltima
    s -= w.Provisional * boolF(c.Concept.Provisional)
    return s
}
```
- Pesos iniciais: area 1.0, unlock 0.8, in_progress 0.5, recent_area 0.7, provisional 0.3; temperatura 0.5. Tudo em `settings`.
- Quando nada cabe no tempo: **sugerir outra categoria** (decidido), não oferecer recurso maior em partes.
- Futuro: botão "pular" com penalidade temporária no candidato recusado.

## 8. Modelo de dados
v0: `settings`, `tracks`, `areas`, `concepts`, `concept_edges`, `resources`, `concept_resources` (com `segment`, ex.: "cap. 5", "12:30–25:00", "problema #146"), `concept_mastery`, `questions`, `study_sessions`, `attempts`.
v1 (`0002`): `flashcards`, `card_reviews`, `session_items`, `recommendations`.

Pontos-chave:
- `concept_resources.segment` permite que um recurso (ex.: o DDIA) cubra vários conceitos.
- Tudo gerado pela IA tem `origin = 'ai'` e `status = 'suggested'` até a aprovação.
- `attempts.context`: `post_lesson | review`; `fsrs_rating` é derivado do `score`.

## 9. Escopo
- **v0:** CRUD do catálogo, lição + seleção, perguntas select geradas por IA (pendentes de aprovação), FSRS por conceito + estágios + fronteira, review só com select, PWA.
- **v1:** flashcards, texto livre com rubrica + contestar, recomendações de recurso alternativo, maratona, limite de review configurável na UI, calibração de tempo.
- **v2:** descoberta de conceitos por IA (sumários dos livros, roadmap.sh), visualização do grafo, ingestão de URL.
- Depois do v0, o app pode virar laboratório de infra/sistemas distribuídos (correção assíncrona com fila, observabilidade, GitOps).

## 10. Infra e deploy
- Front no **Cloudflare Pages** (build `frontend/`, saída `dist`, watch `frontend/**`, `api/**`).
- Backend + Postgres no **Railway** (Dockerfile em `backend/`, watch `backend/**`, `api/**`; goose no start).
- Deploys de front e back isolados. Domínio próprio: `app.` → Pages, `api.` → Railway, CORS só para `app.` (alternativa: Pages Function fazendo proxy de `/api`).
- App e banco numa região perto de Tóquio.

## 11. Rotas v0
| Rota | Função |
|---|---|
| `GET/POST/PATCH/DELETE /api/v1/{areas,concepts,resources}` | Catálogo |
| `POST /api/v1/concepts/{id}/edges` | Dependências |
| `POST /api/v1/lessons/pick` | `{category, minutes?, marathon?}` → recurso ou sugestão de categoria |
| `POST /api/v1/lessons/{id}/complete` | Marca como feito, devolve perguntas rápidas |
| `GET /api/v1/reviews/queue` | Fila de review vencida |
| `POST /api/v1/attempts` | Responde; atualiza FSRS e estágio |
| `POST /api/v1/concepts/{id}/questions:generate` | IA sugere perguntas |

## 12. Próximos passos
1. Gerar o esqueleto do repositório (openapi, migration 0001, sqlc, Makefile, compose, workflows, main.go)
2. Prompts da IA para gerar e corrigir perguntas
3. Lista inicial de conceitos de uma área (incremental)
