package domain

// StarterProfilePresets returns the built-in customizable LifeGame templates.
// Index 0 ("principal_ai_ascendant") is the default profile seeded on first run.
func StarterProfilePresets() []ProfileExportBundle {
	return []ProfileExportBundle{
		PrincipalAIAscendantPreset(),
		AcademicScholarPreset(),
		IndieFounderPreset(),
		CustomBlankSlatePreset(),
	}
}

// PrincipalAIAscendantPreset returns the exact default profile seeded from the user's Second Brain.
func PrincipalAIAscendantPreset() ProfileExportBundle {
	return ProfileExportBundle{
		Slug:                "principal_ai_ascendant",
		Name:                "Principal AI Ascendant",
		Description:         "5-Year Sovereign Mastery Arc across Agentic AI, Cloud/Security Infra, Meta-Cognition, Bouldering Vitality, High-TC Leverage, and Deep Discipline.",
		WeeklyCapacityHours: 18.0,
		WorkBaselineHours:   40.0,
		Attributes: []AttributeExportEntry{
			{
				Code:        "AGENTIC",
				Name:        "Agentic AI & ML Engineering",
				Description: "Autonomous agent architectures, MCP ecosystems, ML pipelines, and GPU inference.",
				Color:       "#7aa2f7",
				Icon:        "🤖",
				Skills: []SkillExportEntry{
					{
						Code:        "agent_arch_mcp",
						Name:        "Agent Architecture & MCP",
						Description: "Claude Architect patterns, MCP spec/MCPA, multi-agent orchestration, agent-trace-lint.",
					},
					{
						Code:        "ml_eng_genai",
						Name:        "ML Engineering & GenAI",
						Description: "ML pipelines, feature engineering, GCP PMLE, Databricks GenAI/ML.",
					},
					{
						Code:        "ai_infra_ops",
						Name:        "AI Infrastructure & Ops",
						Description: "NVIDIA NCP-AII/NCP-AIO, GPU/inference serving, observability.",
					},
				},
			},
			{
				Code:        "INFRA",
				Name:        "Systems, Cloud & Security",
				Description: "Distributed Go systems, Kubernetes/IaC, and offensive/defensive AI & infra security.",
				Color:       "#2ac3de",
				Icon:        "🛡️",
				Skills: []SkillExportEntry{
					{
						Code:        "go_backend_cs",
						Name:        "Go, Backend & CS Mastery",
						Description: "Go systems, DS&A + System Design interview loop prep.",
					},
					{
						Code:        "k8s_cloud_native",
						Name:        "Kubernetes & Cloud Native",
						Description: "CKA/CKS, Terraform IaC, Linux systems.",
					},
					{
						Code:        "ai_infra_security",
						Name:        "AI & Infra Security",
						Description: "OAuth 2.1/guardrails, Linux wargames/Bandit, supply-chain & LLM pipeline security.",
					},
				},
			},
			{
				Code:        "COGNITION",
				Name:        "Mental Models & Meta-Learning",
				Description: "Probabilistic reasoning, strategic game theory, and deliberate neuroplastic learning.",
				Color:       "#bb9af7",
				Icon:        "🧠",
				Skills: []SkillExportEntry{
					{
						Code:        "first_principles_prob",
						Name:        "First-Principles & Probabilistic Thinking",
						Description: "Bayesian/Monte Carlo modeling, calibrated decision gates.",
					},
					{
						Code:        "game_theory_leverage",
						Name:        "Game Theory, Leverage & Pattern Recognition",
						Description: "Strategic positioning, non-linear career leverage.",
					},
					{
						Code:        "neuro_behavioral",
						Name:        "Neuroplasticity & Behavioral Psychology",
						Description: "Deliberate practice, active recall, habit science.",
					},
				},
			},
			{
				Code:        "VITALITY",
				Name:        "Climbing, Conditioning & Energy",
				Description: "Indoor bouldering progression, connective tissue longevity, and biological energy governance.",
				Color:       "#9ece6a",
				Icon:        "🧗",
				Skills: []SkillExportEntry{
					{
						Code:        "bouldering_prog",
						Name:        "Indoor Bouldering Progression",
						Description: "Footwork, hip mechanics, route reading, V3 → V4 → V5 → V6 milestones.",
					},
					{
						Code:        "tendon_resilience",
						Name:        "Tendon Resilience & Antagonists",
						Description: "Injury prevention, 48h recovery discipline, hangboard progression.",
					},
					{
						Code:        "energy_governance",
						Name:        "Energy & Attention Governance",
						Description: "Sleep, recovery deloads, sustainable weekly hour load.",
					},
				},
			},
			{
				Code:        "LEVERAGE",
				Name:        "Career Capital, Wealth & Venture",
				Description: "Quantified Principal-level impact, global $200K–$400K TC loops, and venture validation.",
				Color:       "#e0af68",
				Icon:        "⚡",
				Skills: []SkillExportEntry{
					{
						Code:        "principal_impact",
						Name:        "Principal Impact & Quantified Proof",
						Description: "High-leverage deliverables with measurable production metrics.",
					},
					{
						Code:        "global_high_tc",
						Name:        "Global High-TC Pipeline",
						Description: "US TN / EMEA / international loops, portfolio positioning toward $200K–$400K TC.",
					},
					{
						Code:        "venture_storytelling",
						Name:        "Venture & Storytelling",
						Description: "Agent Governance Gateway validation, technical persuasion, writing.",
					},
				},
			},
			{
				Code:        "DISCIPLINE",
				Name:        "Consistency & Deep Execution",
				Description: "66-day automaticity, uninterrupted deep-work sprints, and ruthless scope control.",
				Color:       "#f7768e",
				Icon:        "🔥",
				Skills: []SkillExportEntry{
					{
						Code:        "boring_middle",
						Name:        "The Boring Middle Adherence",
						Description: "66-day automaticity, zero >10-day habit dropouts.",
					},
					{
						Code:        "deep_work_velocity",
						Name:        "Deep Work & Sprint Velocity",
						Description: "Uninterrupted Pomodoro execution, reliable story-point estimation.",
					},
					{
						Code:        "scope_priority",
						Name:        "Scope & Priority Control",
						Description: "Killing low-EV distractions, enforcing weekly hour caps.",
					},
				},
			},
		},
		Links: []LinkExportEntry{
			// Default mappings for HabitTypes, common Tags, and Categories
			{EntityType: "habit_type", EntityRef: "fitness", SkillCode: "bouldering_prog", WeightPct: 70},
			{EntityType: "habit_type", EntityRef: "fitness", SkillCode: "boring_middle", WeightPct: 30},
			{EntityType: "habit_type", EntityRef: "learning", SkillCode: "neuro_behavioral", WeightPct: 60},
			{EntityType: "habit_type", EntityRef: "learning", SkillCode: "boring_middle", WeightPct: 40},
			{EntityType: "habit_type", EntityRef: "meditation", SkillCode: "energy_governance", WeightPct: 70},
			{EntityType: "habit_type", EntityRef: "meditation", SkillCode: "boring_middle", WeightPct: 30},
			{EntityType: "habit_type", EntityRef: "general", SkillCode: "boring_middle", WeightPct: 100},
			{EntityType: "tag", EntityRef: "agentic", SkillCode: "agent_arch_mcp", WeightPct: 100},
			{EntityType: "tag", EntityRef: "mcp", SkillCode: "agent_arch_mcp", WeightPct: 100},
			{EntityType: "tag", EntityRef: "ml", SkillCode: "ml_eng_genai", WeightPct: 100},
			{EntityType: "tag", EntityRef: "gpu", SkillCode: "ai_infra_ops", WeightPct: 100},
			{EntityType: "tag", EntityRef: "go", SkillCode: "go_backend_cs", WeightPct: 100},
			{EntityType: "tag", EntityRef: "k8s", SkillCode: "k8s_cloud_native", WeightPct: 100},
			{EntityType: "tag", EntityRef: "security", SkillCode: "ai_infra_security", WeightPct: 100},
			{EntityType: "tag", EntityRef: "climbing", SkillCode: "bouldering_prog", WeightPct: 70},
			{EntityType: "tag", EntityRef: "climbing", SkillCode: "tendon_resilience", WeightPct: 30},
			{EntityType: "tag", EntityRef: "career", SkillCode: "global_high_tc", WeightPct: 100},
			{EntityType: "tag", EntityRef: "venture", SkillCode: "venture_storytelling", WeightPct: 100},
			{EntityType: "category", EntityRef: "agentic", SkillCode: "agent_arch_mcp", WeightPct: 100},
			{EntityType: "category", EntityRef: "infra", SkillCode: "go_backend_cs", WeightPct: 100},
			{EntityType: "category", EntityRef: "cognition", SkillCode: "first_principles_prob", WeightPct: 100},
			{EntityType: "category", EntityRef: "vitality", SkillCode: "bouldering_prog", WeightPct: 100},
			{EntityType: "category", EntityRef: "leverage", SkillCode: "principal_impact", WeightPct: 100},
			{EntityType: "category", EntityRef: "discipline", SkillCode: "deep_work_velocity", WeightPct: 100},
		},
	}
}

// AcademicScholarPreset returns the Academic Scholar starter template.
func AcademicScholarPreset() ProfileExportBundle {
	return ProfileExportBundle{
		Slug:                "academic_scholar",
		Name:                "Academic Scholar",
		Description:         "University & graduate research mastery across coursework, thesis output, exams, labs, grants, and health.",
		WeeklyCapacityHours: 25.0,
		WorkBaselineHours:   25.0,
		Attributes: []AttributeExportEntry{
			{
				Code: "COURSEWORK", Name: "GPA & Coursework", Description: "Lectures, problem sets, and seminar excellence.", Color: "#7aa2f7", Icon: "📚",
				Skills: []SkillExportEntry{
					{Code: "problem_sets", Name: "Problem Sets & Assignments", Description: "Timely high-accuracy problem set completion."},
					{Code: "lecture_synthesis", Name: "Lecture Synthesis & Notes", Description: "Active note condensation and concept mapping."},
				},
			},
			{
				Code: "RESEARCH", Name: "Research & Thesis", Description: "Literature reviews, experiments, and peer-reviewed publications.", Color: "#bb9af7", Icon: "🔬",
				Skills: []SkillExportEntry{
					{Code: "lit_review", Name: "Literature Mastery", Description: "Deep paper reading and citation synthesis."},
					{Code: "academic_writing", Name: "Thesis & Paper Writing", Description: "Drafting manuscripts, proofs, and figures."},
				},
			},
			{
				Code: "EXAMS", Name: "Exam Mastery", Description: "Spaced repetition, mock exams, and timed recall.", Color: "#e0af68", Icon: "🎯",
				Skills: []SkillExportEntry{
					{Code: "active_recall", Name: "Spaced Repetition & Recall", Description: "Anki/flashcards and closed-book practice."},
					{Code: "mock_drills", Name: "Timed Exam Simulation", Description: "Past-paper timed drills under pressure."},
				},
			},
			{
				Code: "LABS", Name: "Technical Labs", Description: "Code implementations, simulations, and lab reproducibility.", Color: "#2ac3de", Icon: "⚗️",
				Skills: []SkillExportEntry{
					{Code: "reproducible_code", Name: "Lab & Compute Pipelines", Description: "Clean reproducible experiments and benchmarks."},
					{Code: "data_analysis", Name: "Statistical Analysis", Description: "Rigorous hypothesis testing and plotting."},
				},
			},
			{
				Code: "GRANTS", Name: "Academic Career & Grants", Description: "Fellowships, conferences, teaching, and advisor alignment.", Color: "#9ece6a", Icon: "🏛️",
				Skills: []SkillExportEntry{
					{Code: "fellowships", Name: "Grants & Fellowships", Description: "Proposals, CVs, and research statements."},
					{Code: "talks_network", Name: "Presentations & Symposia", Description: "Conference talks, posters, and collaborations."},
				},
			},
			{
				Code: "BALANCE", Name: "Health & Balance", Description: "Sleep, exercise, and sustainable scholarly stamina.", Color: "#f7768e", Icon: "🌿",
				Skills: []SkillExportEntry{
					{Code: "scholar_fitness", Name: "Physical Movement", Description: "Consistent aerobic and strength sessions."},
					{Code: "deep_study_rhythm", Name: "Pomodoro Study Cadence", Description: "Sustained focus without burnout."},
				},
			},
		},
	}
}

// IndieFounderPreset returns the Indie Founder starter template.
func IndieFounderPreset() ProfileExportBundle {
	return ProfileExportBundle{
		Slug:                "indie_founder",
		Name:                "Indie Founder",
		Description:         "Bootstrapped & venture builder progression across product velocity, distribution, revenue ops, insight, brand, and vitality.",
		WeeklyCapacityHours: 20.0,
		WorkBaselineHours:   40.0,
		Attributes: []AttributeExportEntry{
			{
				Code: "PRODUCT", Name: "Product & Engineering", Description: "Shipping fast, reliable software users pay for.", Color: "#7aa2f7", Icon: "🚀",
				Skills: []SkillExportEntry{
					{Code: "core_shipping", Name: "Core Feature Velocity", Description: "Rapid end-to-end shipping and UX polish."},
					{Code: "reliability_ops", Name: "Architecture & Uptime", Description: "Zero-drama infrastructure and billing reliability."},
				},
			},
			{
				Code: "GROWTH", Name: "Distribution & Sales", Description: "Outbound, SEO, demos, and closing recurring revenue.", Color: "#e0af68", Icon: "📈",
				Skills: []SkillExportEntry{
					{Code: "sales_pipeline", Name: "Direct Sales & Demos", Description: "Customer calls, onboarding, and conversion."},
					{Code: "organic_reach", Name: "SEO, Content & Launches", Description: "Compounding acquisition channels."},
				},
			},
			{
				Code: "FINANCE", Name: "Operations & Finance", Description: "MRR unit economics, runway, and legal hygiene.", Color: "#9ece6a", Icon: "💎",
				Skills: []SkillExportEntry{
					{Code: "unit_economics", Name: "MRR, Churn & Pricing", Description: "Margin optimization and retention metrics."},
					{Code: "ops_automation", Name: "Systems & Automation", Description: "Automating support and back-office ops."},
				},
			},
			{
				Code: "INSIGHT", Name: "Domain Insight", Description: "Customer discovery and sharp market positioning.", Color: "#bb9af7", Icon: "🔭",
				Skills: []SkillExportEntry{
					{Code: "user_interviews", Name: "Customer Discovery", Description: "Deep problem interviews and JTBD clarity."},
					{Code: "strategy_moat", Name: "Positioning & Moat", Description: "Pricing power and competitive differentiation."},
				},
			},
			{
				Code: "BRAND", Name: "Network & Brand", Description: "Building in public, partnerships, and founder reputation.", Color: "#2ac3de", Icon: "🌐",
				Skills: []SkillExportEntry{
					{Code: "public_writing", Name: "Writing & Storytelling", Description: "Essays, changelogs, and technical demos."},
					{Code: "founder_allies", Name: "Founder Network", Description: "Masterminds, partnerships, and advisors."},
				},
			},
			{
				Code: "VITALITY", Name: "Vitality", Description: "Founder stamina, strength, and focus discipline.", Color: "#f7768e", Icon: "⚡",
				Skills: []SkillExportEntry{
					{Code: "founder_health", Name: "Strength & Recovery", Description: "Training, sleep, and stress resilience."},
					{Code: "sprint_cadence", Name: "Execution Cadence", Description: "Weekly sprint shipping streak."},
				},
			},
		},
	}
}

// CustomBlankSlatePreset provides a clean 6-slot customizable frame for interactive editing.
func CustomBlankSlatePreset() ProfileExportBundle {
	return ProfileExportBundle{
		Slug:                "custom_blank_slate",
		Name:                "Custom Blank Slate",
		Description:         "Customizable LifeGame canvas — rename attributes and skills in Character → Stat Editor (S).",
		WeeklyCapacityHours: 18.0,
		WorkBaselineHours:   40.0,
		Attributes: []AttributeExportEntry{
			{Code: "CRAFT", Name: "Core Craft", Description: "Primary technical or creative domain.", Color: "#7aa2f7", Icon: "⚒️", Skills: []SkillExportEntry{{Code: "craft_1", Name: "Deliberate Practice", Description: "Focused skill building."}}},
			{Code: "MIND", Name: "Mind & Knowledge", Description: "Study, reading, and synthesis.", Color: "#bb9af7", Icon: "📖", Skills: []SkillExportEntry{{Code: "mind_1", Name: "Deep Reading & Notes", Description: "Knowledge compounding."}}},
			{Code: "BODY", Name: "Body & Vitality", Description: "Training, nutrition, and sleep.", Color: "#9ece6a", Icon: "💪", Skills: []SkillExportEntry{{Code: "body_1", Name: "Training Consistency", Description: "Physical conditioning."}}},
			{Code: "OUTPUT", Name: "Projects & Output", Description: "Tangible shipped work.", Color: "#e0af68", Icon: "🏗️", Skills: []SkillExportEntry{{Code: "output_1", Name: "Shipped Milestones", Description: "Completed deliverables."}}},
			{Code: "COMMUNITY", Name: "Career & Community", Description: "Relationships, leadership, and impact.", Color: "#2ac3de", Icon: "🤝", Skills: []SkillExportEntry{{Code: "comm_1", Name: "Outreach & Impact", Description: "Service and career capital."}}},
			{Code: "RITUAL", Name: "Discipline & Ritual", Description: "Daily consistency and focus.", Color: "#f7768e", Icon: "🕯️", Skills: []SkillExportEntry{{Code: "ritual_1", Name: "Daily Adherence", Description: "Showing up every day."}}},
		},
	}
}
