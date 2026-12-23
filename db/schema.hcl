// The rulings of learn.keyforge.cards and their review. CI applies this
// schema with Atlas before each deploy. A ruling never loses its history:
// each change is a new row in ruling_revisions.
schema "keyforge_learn" {}

// One ruling. Its text is in its newest revision.
table "rulings" {
  schema = schema.keyforge_learn

  column "id" {
    type    = uuid
    null    = false
    default = sql("gen_random_uuid()")
  }

  // faq: a question and an answer. commentary: a note on a card, with no
  // question. ruling: an official FFG ruling outside the FAQ. rule: one
  // glossary rule, with its name as the question. timing: the timing chart.
  // quick: a quick answer of learn.keyforge.cards, never sent to Archon
  // Arcana. errata: an official errata of the master rulebook, with its
  // name as the question.
  column "kind" {
    type = text
    null = false
  }

  // Who made the ruling, from the highest to the lowest: mbr (the FAQ of the
  // master rulebook, kept word for word), gg (Ghost Galaxy), ffg (Fantasy
  // Flight Games) and community.
  column "authority" {
    type = text
    null = false
  }

  // published, or withdrawn. The review adds idea, draft and in_review.
  column "status" {
    type    = text
    null    = false
    default = "published"
  }

  // The source of an imported ruling, such as "mrb-faq:12": the record
  // prefix of the source and the position in it. The Codex shows it as the
  // record ID. A second import finds the ruling by it.
  column "import_key" {
    type = text
    null = true
  }

  // The source text that a proposed ruling rewrites, such as a Bad Penny
  // Press issue. Empty for a ruling without one.
  column "origin_title" {
    type    = text
    null    = false
    default = ""
  }

  column "origin_url" {
    type    = text
    null    = false
    default = ""
  }

  column "origin_text" {
    type    = text
    null    = false
    default = ""
  }

  // The "## " heading of the ruling in the master rulebook, such as "Timing"
  // for a FAQ. The glossary groups the FAQs by it. Only learn uses it: the
  // export to Archon Arcana does not.
  column "mbr_heading" {
    type    = text
    null    = false
    default = ""
  }

  // The FAQ section of the master rulebook: general, card, or empty if the
  // rulebook does not have the ruling. Only learn uses it.
  column "mbr_section" {
    type    = text
    null    = false
    default = ""
  }

  // The title of the glossary entry of a commentary, such as "Most Powerful"
  // for a commentary on that rule. Empty uses the first card. The import
  // never changes it. Only learn uses it.
  column "entry_title" {
    type    = text
    null    = false
    default = ""
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  column "updated_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.id]
  }

  index "rulings_import_key" {
    unique  = true
    columns = [column.import_key]
  }

  check "rulings_kind" {
    expr = "kind IN ('faq', 'commentary', 'ruling', 'rule', 'timing', 'quick', 'errata', 'open_question')"
  }

  check "rulings_mbr_section" {
    expr = "mbr_section IN ('', 'general', 'card')"
  }

  check "rulings_authority" {
    expr = "authority IN ('mbr', 'gg', 'ffg', 'community')"
  }

  check "rulings_status" {
    expr = "status IN ('idea', 'draft', 'in_review', 'published', 'withdrawn', 'deleted', 'duplicate')"
  }
}

// One version of a ruling. Rows are only added, never changed or deleted.
table "ruling_revisions" {
  schema = schema.keyforge_learn

  column "id" {
    type    = uuid
    null    = false
    default = sql("gen_random_uuid()")
  }

  column "ruling_id" {
    type = uuid
    null = false
  }

  // 1 for the first revision of a ruling, then 2, 3 and on.
  column "number" {
    type = integer
    null = false
  }

  // The question, in wikitext. Empty for commentary.
  column "question" {
    type = text
    null = false
  }

  // The answer or the note, in wikitext.
  column "answer" {
    type = text
    null = false
  }

  // The date of the ruling, if the source gives one. date_raw keeps the
  // source text, which is the truth.
  column "ruled_on" {
    type = date
    null = true
  }

  // The raw fields of the Archon Arcana {{RuleData}} template.
  column "date_raw" {
    type = text
    null = false
  }
  column "aa_type" {
    type = text
    null = false
  }
  column "aa_source" {
    type = text
    null = false
  }
  column "aa_pages" {
    type = text
    null = false
  }
  column "aa_option1" {
    type = text
    null = false
  }

  // import, new, wording (the text changed) or metadata (only the cards or
  // the fields changed). flag brings the ruling up for review with a note. withdraw, delete and duplicate propose to end the
  // ruling: their publication sets the ruling status to withdrawn, deleted
  // or duplicate.
  column "change" {
    type = text
    null = false
  }

  // The login user ID of the author. NULL for an import.
  column "author_id" {
    type = text
    null = true
  }

  // The ruling that a duplicate revision merges this ruling into.
  column "duplicate_of" {
    type = uuid
    null = true
  }

  // The name of the author when they wrote the revision.
  column "author_name" {
    type    = text
    null    = false
    default = ""
  }

  column "note" {
    type    = text
    null    = false
    default = ""
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.id]
  }

  foreign_key "ruling_revisions_ruling_fk" {
    columns     = [column.ruling_id]
    ref_columns = [table.rulings.column.id]
    on_delete   = CASCADE
  }

  foreign_key "ruling_revisions_duplicate_fk" {
    columns     = [column.duplicate_of]
    ref_columns = [table.rulings.column.id]
    on_delete   = SET_NULL
  }

  unique "ruling_revisions_number_key" {
    columns = [column.ruling_id, column.number]
  }

  check "ruling_revisions_change" {
    expr = "change IN ('import', 'new', 'wording', 'metadata', 'withdraw', 'delete', 'duplicate', 'flag')"
  }
}

// The cards that a revision applies to, by the card ID of the dataset.
table "revision_cards" {
  schema = schema.keyforge_learn

  column "revision_id" {
    type = uuid
    null = false
  }

  column "card_id" {
    type = text
    null = false
  }

  primary_key {
    columns = [column.revision_id, column.card_id]
  }

  foreign_key "revision_cards_revision_fk" {
    columns     = [column.revision_id]
    ref_columns = [table.ruling_revisions.column.id]
    on_delete   = CASCADE
  }

  index "revision_cards_card" {
    columns = [column.card_id]
  }
}

// The source of each Archon Arcana page, as the last import read it. The
// export puts the newest rulings into it, so the page keeps its layout.
table "aa_pages" {
  schema = schema.keyforge_learn

  // The import key prefix of the page, such as "aa-faq".
  column "page" {
    type = text
    null = false
  }

  column "source" {
    type = text
    null = false
  }

  // The record key of a glossary page, such as "mrb-glossary:ward" for
  // "aa-glossary:Ward". NULL for another page.
  column "record_key" {
    type = text
    null = true
  }

  column "imported_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.page]
  }
}

// The verdicts on a revision. A draft needs 2 judge approvals of its newest
// revision, then it is in review. An editor who did not draft it publishes
// it. A new revision needs new approvals.
table "ruling_reviews" {
  schema = schema.keyforge_learn

  column "id" {
    type    = uuid
    null    = false
    default = sql("gen_random_uuid()")
  }

  column "ruling_id" {
    type = uuid
    null = false
  }

  // The revision number that the verdict is on.
  column "revision" {
    type = integer
    null = false
  }

  // The login user ID of the reviewer.
  column "reviewer_id" {
    type = text
    null = false
  }

  // The name of the reviewer at the time of the verdict.
  column "reviewer_name" {
    type    = text
    null    = false
    default = ""
  }

  column "role" {
    type = text
    null = false
  }

  column "verdict" {
    type = text
    null = false
  }

  column "note" {
    type    = text
    null    = false
    default = ""
  }

  // A "changes" verdict that a judge or an editor dismissed no longer
  // holds the ruling back. NULL for a verdict that holds.
  column "dismissed_by" {
    type = text
    null = true
  }

  column "dismissed_name" {
    type = text
    null = true
  }

  column "dismissed_at" {
    type = timestamptz
    null = true
  }

  // The Discord user whose reaction gave the verdict, or NULL for a verdict
  // from the site. The bot keeps the reactions in step with the verdicts.
  column "discord_id" {
    type = text
    null = true
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.id]
  }

  foreign_key "ruling_reviews_ruling_fk" {
    columns     = [column.ruling_id]
    ref_columns = [table.rulings.column.id]
    on_delete   = CASCADE
  }

  index "ruling_reviews_one" {
    unique  = true
    columns = [column.ruling_id, column.revision, column.reviewer_id, column.role]
  }

  # The newest review of a reviewer gives the name of an author of a
  # revision without one, for each row of the records list.
  index "ruling_reviews_reviewer" {
    on {
      column = column.reviewer_id
    }
    on {
      column = column.created_at
      desc   = true
    }
  }

  check "ruling_reviews_role" {
    expr = "role IN ('judge', 'editor')"
  }

  check "ruling_reviews_verdict" {
    expr = "verdict IN ('approve', 'changes', 'skip')"
  }
}

// The Discord servers that the bot is in. The bot reports them to the bot
// API. An admin turns the assessments posts of a server on, on the rulings
// servers page.
table "discord_servers" {
  schema = schema.keyforge_learn

  // The Discord server (guild) ID.
  column "guild_id" {
    type = text
    null = false
  }

  // The server name at the last report of the bot.
  column "name" {
    type    = text
    null    = false
    default = ""
  }

  // Whether the bot posts the assessments in the server.
  column "assessments" {
    type    = boolean
    null    = false
    default = false
  }

  // The login user ID of the admin who changed the switch last.
  column "changed_by" {
    type    = text
    null    = false
    default = ""
  }

  // The last report of the bot. A server that the bot left keeps its row.
  column "seen_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.guild_id]
  }
}

// The reviewers who asked the bot to add them to each assessments post, so
// that the posts show in their Discord channel lists. Discord notifies them
// of each add. A row is the opt-in; no row is the default, off.
table "discord_follows" {
  schema = schema.keyforge_learn

  // The login user ID of the reviewer.
  column "user_id" {
    type = text
    null = false
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.user_id]
  }
}

// The revisions of a document that the review edits as one text, such as
// the Comprehensive Timing Chart. learn.keyforge.cards is the source of
// truth of a document: Archon Arcana gets an export. A revision never
// changes; its state comes from the rows of document_decisions.
table "document_revisions" {
  schema = schema.keyforge_learn

  column "id" {
    type    = uuid
    null    = false
    default = sql("gen_random_uuid()")
  }

  // The document, such as "comprehensive-timing-chart".
  column "document" {
    type = text
    null = false
  }

  // 1 for the first revision of a document, then 2, 3 and on.
  column "number" {
    type = integer
    null = false
  }

  // The whole document, in Markdown.
  column "body" {
    type = text
    null = false
  }

  // The published revision that this revision changes. NULL for the seed.
  column "base" {
    type = integer
    null = true
  }

  // The open revision that this revision takes the place of, or NULL.
  column "replaces" {
    type = integer
    null = true
  }

  // seed: the first text. suggestion: a change for the reviewers. agentic: a
  // change that an agent wrote, which only the agentic role sees.
  column "kind" {
    type = text
    null = false
  }

  // The login user ID of the author. NULL for the seed.
  column "author_id" {
    type = text
    null = true
  }

  column "author_name" {
    type    = text
    null    = false
    default = ""
  }

  column "note" {
    type    = text
    null    = false
    default = ""
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.id]
  }

  unique "document_revisions_number" {
    columns = [column.document, column.number]
  }

  check "document_revisions_kind" {
    expr = "kind IN ('seed', 'suggestion', 'agentic')"
  }
}

// The decisions on the document revisions. The newest decision on a
// revision is its state: publish, reject, withdraw (by the author), or
// promote (an agentic revision goes to the reviewers).
table "document_decisions" {
  schema = schema.keyforge_learn

  column "id" {
    type    = uuid
    null    = false
    default = sql("gen_random_uuid()")
  }

  column "document" {
    type = text
    null = false
  }

  column "revision" {
    type = integer
    null = false
  }

  column "verdict" {
    type = text
    null = false
  }

  // The login user ID of the reviewer. NULL for the seed.
  column "reviewer_id" {
    type = text
    null = true
  }

  column "reviewer_name" {
    type    = text
    null    = false
    default = ""
  }

  column "note" {
    type    = text
    null    = false
    default = ""
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.id]
  }

  foreign_key "document_decisions_revision_fk" {
    columns     = [column.document, column.revision]
    ref_columns = [table.document_revisions.column.document, table.document_revisions.column.number]
    on_delete   = CASCADE
  }

  index "document_decisions_revision" {
    columns = [column.document, column.revision]
  }

  check "document_decisions_verdict" {
    expr = "verdict IN ('publish', 'reject', 'withdraw', 'promote')"
  }
}

// The proposals that an agent wrote, from cmd/agentic-import. Only the
// agentic role sees them. A promotion makes the proposal a normal ruling
// revision for the reviewers; the other ruling queries never read this table.
table "agentic_proposals" {
  schema = schema.keyforge_learn

  column "id" {
    type    = uuid
    null    = false
    default = sql("gen_random_uuid()")
  }

  // The review that wrote the proposal, such as "rulebook v18.5".
  column "batch" {
    type = text
    null = false
  }

  // new: a new ruling. wording: new text for a ruling. flag: a note that
  // brings a published ruling up for review.
  column "change" {
    type = text
    null = false
  }

  // The ruling that a wording or a flag changes. NULL for a new ruling.
  column "ruling_id" {
    type = uuid
    null = true
  }

  // The revision of the ruling that the agent read. A newer revision makes
  // the proposal stale.
  column "base" {
    type = integer
    null = true
  }

  // The kind of a new ruling, such as "rule".
  column "kind" {
    type    = text
    null    = false
    default = ""
  }

  column "question" {
    type    = text
    null    = false
    default = ""
  }

  column "answer" {
    type    = text
    null    = false
    default = ""
  }

  // The reason for the proposal, for the reviewers.
  column "note" {
    type    = text
    null    = false
    default = ""
  }

  // Dataset card IDs of a new ruling.
  column "cards" {
    type    = sql("text[]")
    null    = false
    default = sql("'{}'::text[]")
  }

  // open, promoted or discarded.
  column "status" {
    type    = text
    null    = false
    default = "open"
  }

  // The ruling that the promotion made or changed.
  column "result_id" {
    type = uuid
    null = true
  }

  column "decider_name" {
    type    = text
    null    = false
    default = ""
  }

  column "decided_at" {
    type = timestamptz
    null = true
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.id]
  }

  foreign_key "agentic_proposals_ruling_fk" {
    columns     = [column.ruling_id]
    ref_columns = [table.rulings.column.id]
    on_delete   = CASCADE
  }

  index "agentic_proposals_status" {
    columns = [column.status]
  }

  check "agentic_proposals_change" {
    expr = "change IN ('new', 'wording', 'flag')"
  }

  check "agentic_proposals_status" {
    expr = "status IN ('open', 'promoted', 'discarded')"
  }
}
