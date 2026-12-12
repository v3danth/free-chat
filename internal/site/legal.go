package site

// legal is the terms of use and privacy policy. They describe what Drift
// actually does; when the code changes what is collected or kept, change
// them too, and bump user.TermsVersion if the terms themselves change.
//
// {operator}, {contact}, {jurisdiction}, {retention} and {keep_deleted}
// are filled from Config. This text is a careful starting point, not legal advice: have a
// lawyer in your jurisdiction review it before launch.
func legal() []Page {
	return []Page{terms(), privacy()}
}

func terms() Page {
	return Page{
		Path: "/terms", Nav: "Terms of use", Legal: true, Updated: "2026-11-19",
		Title:       "Terms of use | Drift",
		Description: "The rules for using Drift: who may use it, what is not allowed, how moderation works, and the legal terms between you and Drift.",
		H1:          "Terms of use",
		Lede:        "These terms are an agreement between you and {operator}, who runs Drift. By ticking the box when you walk in, you agree to them. If you do not agree, do not use Drift.",
		Sections: []Section{
			{H2: "1. Who can use Drift", Body: []string{
				"You must be at least 18 years old, and old enough to agree to these terms where you live. Drift is an adult space: conversations may include flirting and adult themes between consenting adults.",
				"You may not use Drift if you have been banned, or if using it is against the law where you are.",
				"Drift does not allow connections through VPNs, proxies, Tor or hosting providers, so that bans cannot be dodged. Apple iCloud Private Relay is allowed.",
			}},
			{H2: "2. Your card and account", Body: []string{
				"Guests make a card that lasts for their visit. Members also give an email and password and keep their name. You are responsible for what happens under your card or account, and for keeping your password private.",
				"Do not pretend to be someone else, a public figure, or a member of Drift's staff.",
			}},
			{H2: "3. What is not allowed", Body: []string{"You must not post, send or do any of the following:"}, Items: []string{
				"Anything sexual involving anyone under 18, real or drawn. We report it to the authorities.",
				"Sharing intimate images of anyone without their consent, including screenshots of photos sent to you on Drift.",
				"Harassment, threats, stalking, or pushing someone after they said no or stopped answering.",
				"Hate speech or slurs attacking people for who they are.",
				"Posting someone's private information, such as their address, workplace or real name, without consent.",
				"Selling sex, advertising, scams, phishing, spam, or repeating the same message over and over.",
				"Anything illegal, or encouraging someone else to break the law.",
				"Bots, scrapers, automated accounts, or attempts to get around bans, limits or other protections.",
				"Malware, or attempts to break into Drift or other people's accounts.",
			}},
			{H2: "4. Photos and private images", Body: []string{
				"Only send photos you have the right to share. Photos sent privately carry the viewer's name, can be set to open once, and show only while held down. No website can fully stop screenshots; Drift makes them harder and warns the sender when it sees one, but cannot promise it.",
				"If someone shares your photo without consent, report it. We remove it and act against the account.",
			}},
			{H2: "5. Moderation", Body: []string{
				"Drift uses automatic tools and human moderators to keep the room safe. Automatic tools may turn insults into silly words, refuse messages with slurs or blocked words, hide the names of other apps, phone numbers, UPI IDs and email addresses until two people choose to get closer, refuse links to other websites, and mute anyone who repeats the same message over and over or keeps sending links.",
				"Moderators may hide or remove content, mute, kick or ban anyone who breaks these terms, at any time and without notice. You can report any message, image or person; reports are read by people.",
			}},
			{H2: "6. Your content", Body: []string{
				"You keep ownership of what you post. So that Drift can work, you give {operator} a worldwide, non-exclusive, royalty-free licence to store, display and send your content to the people you share it with, and to review it for moderation. This licence ends when your content is deleted, except where we must keep it for a report or by law.",
				"Messages, letters and images are deleted automatically after {retention}.",
			}},
			{H2: "7. Meeting people", Body: []string{
				"People on Drift are strangers, and we do not check who anyone is. Be careful what you share, and take care if you decide to meet anyone offline: meet in public and tell a friend. You are responsible for your own interactions.",
			}},
			{H2: "8. No guarantees", Body: []string{
				"Drift is provided as it is and as available. We do not promise it will always be online, free of errors, or that other users will behave well. To the fullest extent the law allows, we disclaim all warranties, express or implied.",
			}},
			{H2: "9. Limits on liability", Body: []string{
				"To the fullest extent the law allows, {operator} is not liable for indirect, incidental or consequential losses, or for anything other users say or do. Our total liability to you for any claim is limited to 100 US dollars. Nothing in these terms limits liability that cannot be limited by law.",
				"You agree to cover {operator}'s losses arising from your breach of these terms or your misuse of Drift.",
			}},
			{H2: "10. Ending your use", Body: []string{
				"You can stop using Drift at any time. We may suspend or end your access if you break these terms or if we must for legal reasons. Sections 6 to 11 survive the end of your use.",
			}},
			{H2: "11. Changes and law", Body: []string{
				"We may change these terms. When we do, we update the date above and ask you to agree again before you continue.",
				"These terms are governed by the laws of {jurisdiction}. If any part is found unenforceable, the rest still applies.",
			}},
			{H2: "12. Contact", Body: []string{
				"Questions about these terms, or legal notices: {contact}.",
			}},
		},
	}
}

func privacy() Page {
	return Page{
		Path: "/privacy", Nav: "Privacy policy", Legal: true, Updated: "2026-12-12",
		Title:       "Privacy policy | Drift",
		Description: "Drift's privacy policy: what Drift collects and why, how long it keeps it, who can see it, and how to ask for your data to be deleted.",
		H1:          "Privacy policy",
		Lede:        "Drift is built to know as little about you as it can. This policy explains what {operator} collects when you use Drift, why, and for how long.",
		Sections: []Section{
			{H2: "What we collect", Items: []string{
				"Your card: the name, gender, age, words, tags and location you type in. Other people in the room see it.",
				"For members: your email address and a one-way hash of your password. Your email is never shown to anyone.",
				"What you send: room messages, private messages, letters and images, so they can be delivered and moderated.",
				"Your IP address, used when you connect to check bans, refuse VPNs and proxies, and look up your country for the flag on your card. We store only a keyed hash of it, never the address itself.",
				"Your country and city, worked out from your IP address each time you connect, to put you in your country's and your city's rooms. Others in those rooms can tell you are from there; nothing finer than a city is ever used. We do not store your city.",
				"A record of what you do that says how trustworthy you are: time in the room, conversations, reports upheld, spam and blocks. It is kept for 30 days and seen only by moderators.",
				"Two device signals, sent when you connect: a random number your browser keeps for Drift (in three places: its storage, its database and a cookie, so clearing one of them keeps it), and a summary of a few coarse settings (screen size, time zone, languages, processor count, platform), sent whole and in three parts, so that a device with one changed setting can still be shown to a moderator as partly similar. The parts also hold the screen space your taskbar or dock leaves, your calendar and number system, and how your browser rounds a few sums. A third signal, the render print, is how your browser draws a small hidden picture, which graphics chip it reports, how it processes a short silent test sound (nothing plays and no microphone is used), and which common fonts are installed. We store only keyed hashes of them. They recognise someone banned who comes back. On the same browser, the new account is banned automatically until the first ban ends. On a similar device from the same network, in the first 7 days of that ban, it is banned automatically for at most 7 days, because two people with the same phone model can share one address; a moderator sees that ban and can make it as long as the first, or lift it, and then a similar device never bans that account again. The same render print together with two of the three parts, from any network, is banned automatically the same way, for at most 7 days, and a moderator can lift it the same way. A weaker match (only a similar device, or only the same render print) is shown to a moderator and decides nothing by itself. They are deleted with the rest of your activity, on the schedule below.",
				"A keyed hash of the network your account was made on (your IP address, or its block on IPv6). When an account is banned, its network is watched for 7 days: a new account made there must solve a harder check, and waits 30 minutes before it can knock or send photos.",
				"Reports you make or that are made about you, and the actions moderators take.",
				"We do not ask for your real name, phone number, date of birth or ID.",
			}},
			{H2: "Why we use it", Items: []string{
				"To run Drift: show your card, deliver what you send, and keep you signed in.",
				"To keep Drift safe: every message, card and letter passes an automatic word filter, and moderators review reports, bans and repeat spam.",
				"Where laws such as the GDPR apply, we rely on providing the service you asked for and on our legitimate interest in keeping people safe. We never use your data for advertising.",
			}},
			{H2: "How long we keep it", Items: []string{
				"Messages and letters: deleted automatically after {retention}.",
				"Photos, voice notes and GIFs: deleted automatically {retention} after they were uploaded or last sent, whichever is later. Your card photo is kept while it is on your card, and one that a report still needs is kept until the moderators decide.",
				"Guest cards: deleted after {retention} without a visit.",
				"Member accounts: kept until you delete yours in Me (see A deleted account below) or ask us to.",
				"A deleted account: when you delete your account in Me, it is switched off at once. Your chats end, nobody can see your card or write to you, your room messages leave the room, and your photos, voice notes and letters (sent and received) are deleted at once. A photo or voice note that a report still needs is kept, hidden, for the moderators: it is deleted when they remove it, or when the account is erased for good. Your card, settings, blocks, room choices, the record of what you do, reports and bans stay with the switched-off account, so signing in with your email and password brings it back. Nobody else can take its name, not even a guest, and its email stays taken meanwhile. If you forget your password, it cannot come back.",
				"{keep_deleted}",
				"If a deleted account is still banned when it is erased for good, we keep a keyed hash of its email until the ban ends, so the same email cannot sign up again, and we ban the network it signed up from for at most 7 days.",
				"Reports and moderation records: kept as long as needed to keep Drift safe, including evidence attached to a report.",
				"Bans by network: only the keyed hash of the IP address, until the ban ends. These bans are always short, because many people can share one address.",
				"Device signals: deleted {retention} after the browser was last seen.",
				"The record of what you do (time in the room, reports, spam, blocks): each entry is deleted after 30 days.",
				"When an account is banned, the hashes of its device signals are kept until the ban ends, even if the account is deleted, so moderators can recognise the browser.",
				"A removed image: we keep a fingerprint (a hash, not the image) so it cannot be uploaded again.",
			}},
			{H2: "Who can see what", Body: []string{
				"Everyone in the room sees your card and your room messages. Private messages go only to the person you send them to. Your profile photo is shown only to people who both chose to get closer with you.",
				"Drift's moderators can see reported content and, for safety reviews, private images; every time staff open someone else's image, it is recorded.",
				"Anyone you talk to can copy or screenshot what you send, and no website can stop that. Every image is marked with the account of the person viewing it, so a leaked copy points back to them.",
				"We do not sell your data, show ads, or use trackers.",
			}},
			{H2: "The law and serious harm", Body: []string{
				"We share data with the police or courts only when the law requires it, or when we believe someone is in immediate danger. We share only what the request needs.",
				"We report child sexual abuse material to the authorities, remove it, and keep the evidence they need.",
			}},
			// Fonts and the face detector are served by Drift itself
			// (web/style.css, web/media/blur.js), so neither is listed.
			{H2: "Other services involved", Items: []string{
				"GIF search is sent from our server to GIPHY. It receives the search words, not your IP address.",
				"Lists of VPN, proxy and Tor addresses are downloaded from public sources. Nothing about you is sent to them.",
				"The list of cities you can pick from comes from GeoNames (geonames.org), used under the Creative Commons Attribution 4.0 licence. The list is kept on our server, so your search is not sent to GeoNames.",
				"Face blurring runs in your browser, on your device, with a face detector that Drift serves itself. Your photos are never sent anywhere else to be blurred. Our server does none of the blurring: it keeps the blurred copy your browser made next to your photo.",
			}},
			// What web/core/keys.js keeps, and the faces the browser's cache
			// keeps (web/core/face.js; internal/avatar caches them for a
			// year). The numbers are the caps in web/room/convos.js and
			// web/room/letters.js, not {retention}.
			{H2: "Stored in your browser", Body: []string{
				"Drift keeps the things below in your browser, on this device, so that you stay signed in and can read your recent chats again after a reload. There are no advertising or tracking cookies.",
				"Closing the tab does not remove them. Pressing Leave Drift, or deleting your account, removes them all from this browser (the faces where your browser can), also the ones left from earlier visits, except the random number, your sound and photo settings, and the name, age, gender and tags you last used (not your email). Clearing this site's data in your browser removes everything, the random number too.",
				"When someone signs in on this browser after a guest, what it kept for that guest is removed, as nobody can come back to that guest card. The faces that guest saw are the exception: they stay in your browser's cache, described below.",
			}, Items: []string{
				"Your login and your card (with your email, for members), so that coming back is one tap.",
				"Copies of your recent private chats: up to 30, each with the other person's card and the last 100 messages. Only chats from the last 7 days are shown. Photos and voice notes are kept only as links, not the files themselves.",
				"For members, the newest 30 letters you received.",
				"The nicknames you gave people, the people you blocked (so you can unblock them), and which view-once photos you opened.",
				"Your sound settings, and the blur and view-once switches for sending photos.",
				"The name, age, gender and tags you last used, so that the enter card is filled in again, even after Leave Drift. Anyone using this browser after you sees them there. Your email is not kept after Leave Drift.",
				"The tab you were on and the chat you had open, so that a reload brings you back. Only that browser tab keeps them, until it is closed or your session ends.",
				"The random number described above, used to recognise someone banned who comes back. It is kept in three places, one of them a cookie only Drift's own pages use.",
				"The faces of the people you saw, which your browser keeps in its cache, with each person's name in the web address. Leave Drift and deleting your account empty that cache, where your browser can; clearing this site's data always does.",
			}},
			{H2: "Counting what gets used", Body: []string{
				"To learn which parts of Drift people use, the page counts taps on some buttons and tabs by name only (for example \"opened the Rooms list\"), and reports errors in its own code. These counts say nothing about who you are: no account, no IP address, no cookie, and nothing you typed. They are kept for at most a day for taps, and until our server restarts for errors.",
			}},
			{H2: "Your choices and rights", Body: []string{
				"You can edit your card at any time, hide your gender from strangers, and choose who may knock. You can delete your account yourself in Me (see How long we keep it for what that does). You can ask for a copy of your data, a correction, or for your account and data to be deleted by writing to {contact}. When we delete an account on request, we remove its card, messages and images; only evidence attached to open reports and active bans stays, for as long as they are needed. Depending on where you live, you may have further rights under laws such as the GDPR, and you may complain to your data protection authority.",
			}},
			{H2: "Adults only", Body: []string{
				"Drift is for people aged 18 and over. If we learn that someone under 18 is using Drift, we remove their account and data.",
			}},
			{H2: "Security", Body: []string{
				"Images have no public address and are sent only to people allowed to see them. Passwords are hashed, IP addresses are stored only as keyed hashes, and data is deleted on the schedule above. No system is perfectly secure, so please do not share anything you could not bear to lose.",
			}},
			{H2: "Changes and contact", Body: []string{
				"If this policy changes, we update the date above. Questions or requests: {contact}.",
			}},
		},
	}
}
