package site

// Pages are Drift's public pages: landing pages first, then the legal
// ones. Each landing page answers one real search with what Drift actually
// does; none is written for a keyword Drift cannot serve.
func Pages() []Page {
	return append(landing(), legal()...)
}

func landing() []Page {
	return []Page{
		{
			Path: "/chat-with-strangers", Nav: "Chat with strangers", Updated: "2026-12-11",
			Title:       "Chat with strangers, free and without sign-up | Drift",
			Description: "Drift is one friendly room for chatting with strangers. Make a card in a few seconds, say hi to the room, and knock to talk one on one. Adults 18+.",
			H1:          "Chat with strangers in one friendly room",
			Lede:        "Drift is a text chat room for adults who want to meet someone new tonight. No app to install and no email needed: make a card, walk in and say hi.",
			Sections: []Section{
				{H2: "How it works", Body: []string{
					"You make a card with a name, your age, who you are and a few words about what you are here for. Everyone in the room sees the card and a masked face drawn from your name, never a photo.",
					"Talk to the whole room, or knock on one person to start a private chat. They choose whether to answer, so every private conversation is one both people wanted.",
				}},
				{H2: "Why people stay", Items: []string{
					"A real room with people in it, not an endless queue of skips.",
					"Private chats open only when the other person answers your knock.",
					"Photos unlock only after both of you choose to get closer.",
					"Block or report anyone at any time; reports are read by real moderators.",
				}},
				{H2: "Made for the late-night crowd", Body: []string{
					"Drift is quiet by design: no ads, no feeds, no follower counts. A guest card disappears when you leave, and messages are deleted after a few days.",
				}},
			},
			FAQ: []QA{
				{"Is Drift free?", "Yes. Walking in as a guest and chatting is free."},
				{"Do I need an account?", "No. A guest picks a name, an age and a gender and agrees to the terms. No email is needed. An account lets you keep your name and add a photo."},
				{"Who can use Drift?", "Adults aged 18 and over. Drift refuses VPNs, proxies and Tor so bans stick."},
			},
		},
		{
			Path: "/anonymous-chat", Nav: "Anonymous chat", Updated: "2026-12-07",
			Title:       "Anonymous chat with a masked face, no email | Drift",
			Description: "Chat anonymously on Drift: a masked face drawn from your name, no email for guests, photos only when both people agree, and messages deleted after days.",
			H1:          "Anonymous chat that stays anonymous",
			Lede:        "On Drift you are a name and a masked face until you decide otherwise. Nobody sees your photo, your email or where exactly you are.",
			Sections: []Section{
				{H2: "What other people see", Body: []string{
					"Your card shows the name you pick, your age and the few words you write. Your face is a low-poly animal mask drawn from your name, coloured by the gender you choose, so everyone has one and nobody needs a photo.",
					"You can hide your gender from strangers; it shows only to people you open a chat with.",
				}},
				{H2: "What Drift keeps", Items: []string{
					"Guests give no email. Members give an email that is never shown to anyone.",
					"Your IP address is only ever stored as a keyed hash, used to enforce bans.",
					"Messages, letters, and the photos and voice notes you send are deleted automatically after a few days.",
					"No ads and no trackers; nothing is sold.",
				}},
				{H2: "Photos on your terms", Body: []string{
					"Profile photos unlock only when both people in a chat choose to get closer. Private photos carry the viewer's name, can be sent view-once, and show only while held down.",
				}},
			},
			FAQ: []QA{
				{"Can people find out who I am?", "Only from what you tell them. Drift shows your chosen name, age and card, nothing else."},
				{"Can someone screenshot my photos?", "No website can block screenshots completely. Drift makes it awkward, warns the sender when it sees a screenshot shortcut, and marks every copy with the viewer's name."},
			},
		},
		{
			Path: "/talk-to-strangers", Nav: "Talk to strangers", Updated: "2026-11-19",
			Title:       "Talk to strangers who want to talk back | Drift",
			Description: "On Drift you knock before a private chat opens, so you only talk to strangers who chose to answer. Free text chat for adults 18+, no sign-up needed.",
			H1:          "Talk to strangers who chose to talk back",
			Lede:        "Random pairing means half your chats start with someone who did not want them. On Drift, a private chat opens only when the other person answers your knock.",
			Sections: []Section{
				{H2: "Knock first", Body: []string{
					"See someone interesting in the room? Send a knock with a first line. They see your card and your words and decide whether to answer, decline, or leave it.",
					"Each person decides who may knock at all: anyone, members only, or nobody.",
				}},
				{H2: "Get closer, step by step", Body: []string{
					"Every chat climbs the same ladder: faces, then talk, then photos once both of you ask for them. Neither side is ever shown more than they agreed to.",
				}},
				{H2: "Kind by default", Items: []string{
					"Insults turn into something silly instead of landing.",
					"Repeating the same line over and over mutes the sender for a while.",
					"Block anyone in one tap; they can no longer see or reach you.",
				}},
			},
			FAQ: []QA{
				{"What if nobody answers my knock?", "Knock someone else. Knocks are limited per minute so nobody is flooded."},
				{"Can I talk in a group?", "Yes. The room is a shared chat everyone can read and join."},
			},
		},
		{
			Path: "/random-chat", Nav: "Random chat", Updated: "2026-12-11",
			Title:       "Random text chat without the roulette | Drift",
			Description: "Drift is random chat the calm way: one room of strangers, text first, and private chats only when both people want them. Free, no app, adults 18+.",
			H1:          "Random chat without the roulette",
			Lede:        "Video roulette sites throw you at whoever is next. Drift puts everyone in one room so you can read the cards, chat with the group and pick who to talk to.",
			Sections: []Section{
				{H2: "Text first", Body: []string{
					"Drift is text chat. Nobody turns on a camera, and nobody sees a photo until both people choose to share one.",
				}},
				{H2: "Still random", Body: []string{
					"The room fills with whoever walks in tonight, from anywhere. Read the cards, say something to the room, or knock on someone whose card made you smile.",
				}},
				{H2: "Safer than a stranger roulette", Items: []string{
					"Adults 18+ only, with real moderators reading reports.",
					"VPNs, proxies and Tor are refused, so a ban sticks.",
					"Other apps' names are hidden until two people choose to get closer, so the room is not a funnel to someone's DMs.",
				}},
			},
			FAQ: []QA{
				{"Is there video chat?", "No. Drift has no video chat. Rooms are text only, and photos are shared only when both people agree."},
				{"Does it work on my phone?", "Yes. Drift runs in the browser on phones and laptops; there is nothing to install."},
			},
		},
		{
			Path: "/omegle-alternative", Nav: "Omegle alternative", Updated: "2026-12-11",
			Title:       "An Omegle alternative for text chat, adults 18+ | Drift",
			Description: "Omegle closed on 8 November 2023. Drift is a different kind of stranger chat: text first, you knock and they choose, and photos only when both agree.",
			H1:          "An Omegle alternative built around choice",
			Lede:        "Omegle closed on 8 November 2023. If you miss talking to strangers, Drift is a text chat room for adults where nobody is paired with you by chance: you knock, and they choose.",
			Sections: []Section{
				{H2: "What happened to Omegle", Body: []string{
					"Omegle opened in 2009. It paired two strangers at random, by text or by video, with no account. It closed on 8 November 2023, after 14 years.",
					"In his closing note, its founder wrote that running the site was no longer sustainable, and that some people had misused it. Drift is not connected to Omegle in any way.",
				}},
				{H2: "What people miss, and what was hard", Body: []string{
					"What people miss is simple: no sign-up, a stranger from anywhere, and a talk that could go anywhere.",
					"What was hard comes with the format. In a random pairing neither person has a say in who comes next. A camera shows you before you know who is looking. A skip button makes it easy to leave before anyone has said a word.",
				}},
				{H2: "How Drift is different", Items: []string{
					"Text first. Rooms are text only, and there is no video chat.",
					"You knock, they choose. A private chat opens only when the other person answers.",
					"Consent before photos. A photo can be sent only in a private chat, after both of you choose to get closer.",
					"Adults only. Drift is for people aged 18 and over.",
					"Real moderators read reports, and you can block anyone at any time.",
				}},
				{H2: "Video roulette and Drift, side by side", Items: []string{
					"Who you meet. Roulette: whoever comes next. Drift: someone whose card you read first.",
					"How a chat starts. Roulette: at once, for both people. Drift: with a knock the other person can answer, decline or leave.",
					"What you show. Roulette: your camera, from the first second. Drift: your card (a name, your age, who you are and a few words) and a masked face. Your city shows unless you hide it. Photos only when both agree.",
					"The pace. Roulette: one person after another. Drift: a room you can sit in, read and join when you like.",
				}},
			},
			FAQ: []QA{
				{"Is Drift the same as Omegle?", "No. Drift is not connected to Omegle and works in a different way: it is a text chat room where you choose who to knock on, not a random video pairing."},
				{"Is there video chat?", "No. Drift has no video chat. Rooms are text only, and photos are shared only when both people agree."},
				{"Do I need an account?", "No. A guest picks a name, an age and a gender and agrees to the terms. No email is needed. An account lets you keep your name and add a photo."},
			},
		},
		{
			Path: "/text-chat", Nav: "Text chat", Updated: "2026-12-11",
			Title:       "Text chat with strangers, no camera needed | Drift",
			Description: "Drift is text chat with strangers for adults 18+. No camera, no app and no email for guests. Talk in the room, or knock to chat one on one. Free.",
			H1:          "Text chat with strangers, no camera needed",
			Lede:        "On Drift you type. There is no video chat, so nobody sees your face or your room, and you can take your time over what to say.",
			Sections: []Section{
				{H2: "Why text", Items: []string{
					"No camera. People see your card and a masked face drawn from your name, never a photo unless you choose to share one.",
					"Calmer. You can read before you answer and think before you send.",
					"Light on data. Text needs far less data than video, so a slow connection is enough.",
					"Forgiving. If your connection drops, your chats wait a short while for you to come back.",
				}},
				{H2: "A room you read first", Body: []string{
					"A room is one page of text that everyone in it can read and write in. When you join, you see up to the last 20 lines, so you can catch up before you say hi.",
					"Rooms are text only: nobody can post a photo there.",
				}},
				{H2: "A knock is text too", Body: []string{
					"To talk to one person, you send a knock. A knock is one text message and cannot carry a photo. Until they answer, you cannot send a second message, so nobody gets a wall of words from a stranger.",
					"The Talk to strangers page, linked below, tells the rest: how a knock is answered, and how two people get closer.",
				}},
			},
			FAQ: []QA{
				{"Can I send photos?", "Only in a private chat, and only after both of you choose to get closer. Rooms are text only."},
				{"Does it work on a slow connection?", "Text needs little data, so a slow connection is enough to chat. If the connection drops, your chats wait a short while for you."},
				{"Do I need to install anything?", "No. Drift runs in the browser on phones and laptops."},
			},
		},
	}
}
