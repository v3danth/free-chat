// Drift: the interface's words, looked up with t(), and the labels for the
// values the server sends (genders, knock settings, report reasons).
// Kept apart so the copy reads as one voice and is reviewed in one place.

const WORDS = {
  tonight: 'Tonight', lounge: 'Lounge', tabs: 'Tonight, Lounge and Chats',
  placeLounge: '{place} lounge', loungeHelp: 'Public. Everyone here can read it. Words only, the last 20 lines.',
  tonightIn: 'Tonight in {place}', hereNowN: '{n} here now', busiest: '{place} is busiest from {from} to {to}.',
  alsoUp: 'Also up in {place}', restOfWorld: 'Rest of the world',
  quietIn: 'Quiet in {place} right now.', nobodyTonight: 'Nobody else is up right now. People drift in all night, check back soon.',
  change: 'Change', whoCanKnock: 'Who can knock on you',
  reachSaved: 'Saved', womenKnock: 'Takes knocks from women', menKnock: 'Takes knocks from men',
  knockedToast: '{name} knocked', see: 'See', mentionGone: 'That message is gone.',
  deskLoadFailed: 'Control panel did not open. Try again.',
  me: 'Me', myCard: 'My card', saveCard: 'Save my card', account: 'Account', leaveDrift: 'Leave Drift',
  leaveDriftHelp: 'Your chats end for everyone. A guest can\'t come back to this card, and Drift deletes it later.',
  saveCardHelp: 'Keep your name and card for next time. Your chats stay open.',
  saveCardBtn: 'Save my card', cardSaved: 'Card saved. Use this email to sign in.',
  changePassword: 'Change password', oldPassword: 'Current password', newPassword: 'New password',
  passwordChanged: 'Password changed.',
  deleteAccount: 'Delete my account',
  deleteHelp: 'Your account is switched off at once. Your chats end, and your photos, voice notes and letters are deleted. A photo or voice note that a report still needs is kept, hidden, for the moderators. {comeBack} If you forget your password, it cannot come back. Type your name, {name}, to delete your account.',
  comeBack: 'To bring the account back, sign in with your email and password.',
  comeBackWithin: 'To bring the account back, sign in with your email and password within {days}. After that it is erased for good.',
  deleteBtn: 'Delete my account', deleted: 'Your account is switched off. Sign in with your email and password to bring it back.',
  deletedWithin: 'Your account is switched off. Sign in with your email and password within {days} to bring it back. After that it is erased for good.',
  deletedOn: 'You deleted this account on {date}.', erasedOn: 'It is erased for good on {date}.', keepAccount: 'Keep my account',
  keepNextCode: 'Each code works once. Type the next code from your authenticator app, then sign in to keep your account.',
  deletedByOwner: 'Deleted by its owner on {date}. They can sign in to bring it back, so what you do here still counts. Mute and Kick are not offered: they do nothing while it is switched off.',
  forStaff: 'Staff accounts are created by the admin.',
  twoStepCode: 'Code from your authenticator app',
  twoStep: 'Two-step sign-in',
  twoStepOn: 'Two-step sign-in is on. Signing in asks for a code from your authenticator app. Lost your phone? Ask the admin to reset it.',
  twoStepHelp: 'Staff tools need a code from an authenticator app (Google Authenticator, 1Password, Authy) as well as your password. Add Drift to the app, then type the 6-digit code it shows.',
  twoStepOpenApp: 'Add to authenticator app',
  twoStepTypeKey: 'Or type this key into the app:',
  twoStepTurnOn: 'Turn on',
  twoStepDone: 'Two-step sign-in is on. Sign in again with your password and a code.',
  heroTonight: 'Flirt on your terms.', heroTonightP: 'Meet people tonight. You choose who can knock.',
  tabGuest: 'Guest', tabSignIn: 'Sign in', tabJoin: 'Create account', enterWays: 'Ways in',
  guestHelp: 'No email needed. If you stop visiting, your card is deleted.',
  joinHelp: 'Use Gmail, Outlook, Yahoo, iCloud or AOL. Add tags later in My card.',
  createAccount: 'Create account', tagsOptional: 'Here to (up to 3, optional)', emailPh: 'you@gmail.com',
  agreeBox: 'I am 18+ and agree to the ', signInAgree: 'By signing in you agree to the ',
  andWord: ' and ', terms: 'Terms of Service', privacy: 'Privacy Policy',
  share: 'Share', sharePhoto: 'Photo', shareVoice: 'Voice note', shareGif: 'GIF',
  gifSearch: 'Search GIFs', gifCredit: 'Powered by GIPHY', gifNone: 'No GIFs for "{query}". Try another word.',
  gifOff: 'GIFs are not set up on this server yet.', gifDown: 'GIFs are not loading right now.',
  voiceNeedsHttps: 'Needs a secure (https) page to use the microphone', voiceUnsupported: 'This browser cannot record',
  guestFace: 'Guests wear the mask drawn from their name. Save your card to add your own photo.',
  city: 'City', cityChange: 'Change', cityNone: 'No city', citySearch: 'Search cities in {country}', cityOnly: 'Cities in {country} only.',
  cityGuessed: 'In {country}. Guessed from your network.', cityPicked: 'In {country}. You picked this.', cityPick: 'In {country}. Pick yours.',
  cityNoMatch: 'No city in {country} is called that. You can only pick a city in the country you are in.',
  cityUseGuess: 'Use the guess', cityWas: 'Your city was {was}. You are in another country now, so it went back to the guess.',
  cityFailed: 'Cities could not be loaded. {why}',
  hideCity: 'Hide my city', hideCityHelp: 'You show under your country only, and leave your city lounge.',
  name: 'Name',
  age: 'Age', gender: 'I am', tags: 'Here to',
  about: 'Bio', aboutPh: 'One line about you', bioOptional: 'Bio (one line, optional)',
  cardKnockedYou: 'Knocked on you', cardKnockSent: 'Knock sent',
  chatting: 'Chatting', placeOf: '{at} of {of}', nextPerson: 'Next person', previousPerson: 'Previous person',
  profileHint: 'Swipe up for the next person. Swipe left to say hi.',
  photo: 'Add a photo',
  enter: 'Enter',
  email: 'Email', password: 'Password', signIn: 'Sign in', back: 'Back',
  room: 'The Room',
  roomClosed: '{name} closed. Back in {main}.',
  rooms: 'Rooms', roomsHelp: 'You hear every room you are in. Leave the ones you do not want.',
  roomsIn: 'Your rooms', roomsMore: 'More rooms', roomHere: 'Showing', roomNew: '{n} new',
  joinRoom: 'Join', leaveRoom: 'Leave',
  sayRoom: 'Message the room', send: 'Send',
  people: 'Here now', chats: 'Chats',
  knock: 'Knock', open: 'Open chat', leave: 'Leave', you: 'you',
  noKnocks: 'Not taking knocks', membersKnock: 'Takes knocks from members', notHere: 'Not here now',
  nobody: 'Nobody matches right now. People drift in all night, check back in a minute.',
  men: 'Men', women: 'Women',
  noChats: 'No chats yet. Knock on someone in Tonight to start one.',
  pickChat: 'Pick a chat on the left.', goTonight: 'Go to Tonight',
  knockTitle: 'Knock on {name}',
  knockHelp: 'Your first message is a knock. Make it count: you get one until they reply.',
  knockPh: 'Write your knock...',
  adminOpens: 'As the admin you need no knock. Your first message opens the chat.',
  knockSent: 'Knock sent', knockSentTo: 'You knocked on {name}',
  knockWait: 'You can write more once {name} replies.',
  knockIn: '{name} knocked',
  knockInHelp: 'Reply below to start talking.',
  replyPh: 'Reply to open the door...',
  msgPh: 'Message...',
  doorOpen: 'You are talking now.',
  gone: '{name} left. This chat ends when either of you leaves.',
  ended: '{name} left. This chat has ended.',
  mentioned: '{name} mentioned you in the room', mentionedIn: '{name} mentioned you in {room}',
  calledAll: '{name} called everyone in the room', calledAllIn: '{name} called everyone in {room}',
  callAnyHint: 'Highlight for everyone here', callAllHint: 'Alert everyone here',
  newLines: '{n} new messages', newLine: '1 new message',
  appHeading: 'Drift chat',
  genderOther: 'Other', genderListTitle: 'How do you describe yourself?', genderSearch: 'Search',
  ownWordHead: 'Not listed', ownWordPlaceholder: 'Write your own, up to 24 letters', ownWordGroup: 'Show me when people filter for',
  ownWordNeedsGroup: 'Pick who sees you in their filters.', ownWordShort: 'Write 2 to 24 letters.', usePick: 'Use this',
  myGenderWord: 'How I describe my gender', myGenderWordHelp: 'From the list, or your own word. Your filter group stays the same.',
  orientationTitle: 'Who I am into', orientationHelp: 'Optional, up to 3. Only you see it until you switch on Show on my card. Nobody can filter by it.',
  showOrientation: 'Show on my card', showOrientationHelp: 'Off by default.',
  flagFace: 'Wear a flag on my face', flagFaceHelp: 'Off by default. Anyone who sees your face sees the flag.',
  riskyHidden: 'Hidden here: where being LGBTQ is a crime, Drift never shows orientation, gender words or flag faces.',
  orientationMax: 'Up to 3.', pride: 'Pride', skipToBox: 'Skip to message box', skipToSide: 'Skip to people and chats', accessibility: 'Accessibility', accessibilityHelp: 'Kept on this device only.',
  sayRoomLabel: 'Read new room messages aloud', sayRoomHelp: 'For screen readers. Private chats are always read.',
  sayRoom_all: 'Every message', sayRoom_mentions: 'Only to me', sayRoom_off: 'Off',
  tapToViewSetting: 'Tap to show private photos', tapToViewHelp: 'One tap shows a photo, a second hides it, instead of press and hold.',
  curtainSetting: 'Hide chats when I look away', curtainHelp: 'Blurs private chats when you switch to another window or app.',
  easyReadSetting: 'Easier reading', easyReadHelp: 'Bigger text, more space between lines and words, softer white on dark grey.', backOnline: 'Back online.', mentionList: 'People to mention', tapToShow: 'Tap to show, tap again to hide', photoViewer: 'Photo', mentionsOfYou: '{n} mentions of you', unreadN: '{n} unread', inReplyTo: 'In reply to', toYou: 'To you', roomMessages: 'Messages in the room', chatMessages: 'Messages with {name}', saidBy: '{name}: {words}', saidToYou: '{name}, to you: {words}', newRoomLines: '{n} new messages in the room',
  newMessageFrom: 'New message from {name}', newMessagesFrom: '{n} new messages from {name}',
  aPhoto: 'a photo', aGif: 'a GIF', aVoiceNote: 'a voice note',
  knocked: 'Knocked',
  decline: 'Pass', declined: '{name} passed on this chat.', declinedHelp: 'No hard feelings. Plenty of people are up tonight.',
  stateBug: 'State bug: {move}',
  gif: 'GIF', gifPlay: 'Play', gifPause: 'Pause',
  mention: 'Mention',
  viewCard: 'View card',
  sounds: 'Sounds', soundsOn: 'Notification sounds',
  vibrate: 'Vibrate on phones',
  block: 'Block', blockName: 'Block {name}', report: 'Report', reportPhoto: 'Report photo', remove: 'Remove', close: 'Close',
  reportTitle: 'Report', reportHelp: 'What is wrong? A moderator will see exactly what you saw.',
  note: 'Anything else (optional)', submit: 'Send report', reported: 'Reported. Thanks.',
  reportFailed: 'Your report was not sent. {why} Your answers are still here.',
  blocked: 'Blocked. Undo in Me, Blocked people.',
  panicDone: '{name} blocked. Chat gone.',
  leaveChat: 'Leave this chat?', leaveOnly: 'Leave chat',
  leaveOnlyHelp: 'The chat ends for both of you. Nobody is blocked, and either of you can knock again.',
  removeChat: 'Remove chat', removeChatHelp: 'This chat has ended. It goes off your list, and nobody is blocked.',
  youLeftChat: 'You left the chat with {name}.', theyLeftChat: '{name} left the chat.',
  leaveAndBlock: 'Leave and block {name}', reportName: 'Report {name}',
  leaveHelp: 'They will not see you again. You can undo it for a few seconds.',
  blockedPeople: 'Blocked people', noBlocked: 'You have not blocked anyone.',
  unblock: 'Unblock', unblocked: '{name} is unblocked.', undo: 'Undo',
  save: 'Save', saved: 'Saved',
  settingFailed: 'Not saved. {why} Your old choice is back.',
  changePhoto: 'Change photo', removePhoto: 'Remove photo',
  filtered: 'filtered',
  desk: 'Control panel', reports: 'Reports', words: 'Banned words', audit: 'Audit log',
  backToChat: 'Back to chat',
  wordHelp: 'Changes reach every live chat within a second. Mask hides the word, Block stops the whole message.',
  wordPh: 'Word or phrase', addWord: 'Add word', mask: 'Mask', blockWord: 'Block',
  wordEmpty: 'Type a word or phrase first.', phraseMask: 'A phrase can only be blocked. Choose Block, or type one word.',
  wordAdded: '"{word}" added.', wordRemoved: '"{word}" removed. Add it again if that was a mistake.',
  noWords: 'No banned words yet. Add one above.',
  queueEmpty: 'Nothing waiting. Quiet night.',
  kick: 'Kick', mute30: 'Mute 30 min', ban24: 'Ban 24h', banIP: 'Ban 24h + network',
  kicked: '{name} was removed from the chat. They can come back.', muted: '{name} is muted for 30 minutes.',
  banned: '{name} is banned for 24 hours.', unbanned: '{name} is no longer banned.',
  unmute: 'Unmute', unmuted: '{name} can write again.', mutedUntil: 'Muted until {time}',
  messageRemoved: 'Message removed.', photoRemoved: 'Photo removed.',
  reportDismissed: 'Report dismissed.', reportsDismissed: '{n} reports dismissed.',
  banTitle: 'Ban {name} for 24 hours?',
  banHelp: 'They leave the chat now and cannot come back for 24 hours. You can undo this from the audit log.',
  banIPHelp: 'They leave the chat now. For 24 hours they cannot come back, and nobody on the same internet connection can join either. You can undo the account ban from the audit log.',
  banConfirm: 'Ban {name}', banIPConfirm: 'Ban {name} and network',
  banLike: 'Same ban as {banned}', bannedLike: '{name} now has the same ban as {banned}.',
  banLikeTitle: 'Give {name} the same ban as {banned}?',
  banLikeHelp: 'Their device looks like the one {banned} used, on the same internet connection, so Drift banned them by itself for at most 7 days. This makes their ban end when the ban on {banned} ends. You can undo it from the audit log.',
  unban: 'Unban', loadFailed: 'Could not load {what}. {why}', tryAgain: 'Try again', loading: 'Loading {what}...',
  reconnecting: 'Reconnecting...',
  noLinks: 'Links to other websites are not allowed on Drift.',
  slowDown: 'Slow down, you are sending too fast.',
  messagesLeft: '{n} messages left this minute.', oneMessageLeft: '1 message left this minute.',
  sendAgainIn: 'Slow down: you can send again in {s} seconds.', sendAgainSoon: 'Slow down: you can send again in a second.',
  sameLine: 'You already sent that. Say something new.',
  micBlocked: 'Allow your microphone to send voice notes.',
  recording: 'Recording... up to 60 seconds.',
  stopRecording: 'Stop',
  voiceTooShort: 'That was too short to send. Close and try again.',
  listenBack: 'Listen back before you send.',
  sendVoice: 'Send voice note',
  sendingVoice: 'Sending...',
  playOnce: 'Play once',
  playOnceHelp: 'They can play it one time.',
  playVoice: 'Play voice note', pauseVoice: 'Pause voice note',
  voiceOnce: 'Plays once',
  voicePlayed: 'Played',
  offline: 'Offline. Trying to reconnect...', tryNow: 'Try now',
  leftRoom: 'You left the room.',
  otherAccount: 'Another tab is now using a different account.',
  welcomeBack: 'Welcome back, {name}', continueAs: 'Continue as {name}',
  pastChat: 'Past chat', pastEnded: 'This chat has ended.', knockAgain: 'Knock again',
  elsewhere: 'Drift is open in another tab.', useHere: 'Use here', photoFailed: 'Your photo was saved, but the preview did not load.',
  tapToView: 'Tap to view',
  onceSealed: 'Photo, view once', onceTap: 'Tap to open', onceSent: 'Sent', onceOpened: 'Opened', onceOpening: 'Opening...',
  markedName: 'Marked with your name', secondsLeft: '{n} seconds',
  holdToView: 'Press and hold to view', holdTag: 'Hold to view', curtain: 'Hidden while you are away',
  captured: '{name} may have screenshotted your photo',
  sendPhotoBtn: 'Send photo', sendTo: 'Send to {name}', cancel: 'Cancel',
  blurFaces: 'Blur faces', gifNoBlur: 'Moving GIFs can\'t be blurred',
  onceHelp: 'View once: they can open it one time, for 10 seconds.',
  keepHelp: 'They can look again: it stays blurred in the chat and shows while held.',
  copiesNamed: 'Screenshots can\'t be blocked on the web, so every copy carries their name.',
  gifNotNamed: 'Screenshots can\'t be blocked on the web, and a moving GIF does not carry their name.',
  openOnce: 'Open once', uploading: 'Uploading...',
  penStart: 'Blur by hand', penHelp: 'Paint over anything to hide.', penUndo: 'Undo stroke', penDiscard: 'Discard', penDone: 'Blurred where you painted. Check nothing was missed.', done: 'Done',
  passedToast: 'Passed on {name}. {left}s to undo.',
  chatRestarted: 'New chat. Your earlier messages are above.',
  nickname: 'Nickname', nicknameAdd: 'Add nickname', nicknameChange: 'Change nickname', nicknameRemove: 'Remove',
  nicknameTitle: 'Nickname for {name}', nicknameHelp: 'Only you see it, on this device. Their real name stays beside it.',
  blurUnavailable: 'This browser can\'t blur photos. Send without blur, or try another browser.',
  findingFaces: 'Finding faces...', facesBlurred: '{n} faces blurred. Check nothing was missed.',
  faceBlurred: '1 face blurred. Check nothing was missed.', noFaces: 'No faces found.',
  blurWhole: 'Blur the whole photo', wholeBlurred: 'Whole photo blurred.',
  reconsiderTitle: 'Send this as it is?', reconsiderHelp: 'Some of these words can land badly. They will be masked if you send it anyway.',
  edit: 'Edit', sendAnyway: 'Send anyway',
  reportThanks: 'A moderator acted on your report.',
  ladder: 'Getting closer',
  closer: 'Get closer', closerWaiting: 'Waiting for {name}. Your ask stays until they answer.',
  closerAsked: '{name} wants to get closer.', closerYes: 'Yes opens photos and voice notes for you both.',
  closerFace: 'Get closer to share photos and voice notes. Only when you both say yes.',
  closeDone: 'You are close. Photos and voice notes are open.', here: 'here', awayStaysOpen: 'Away, chat stays open', onlineNow: 'Online now', awayNow: 'Away',
  closeBanner: 'You both chose to get closer. Photos and voice notes are open.',
  callVoice: 'Voice call',
  callRinging: 'Ringing...',
  callIncoming: 'Incoming voice call',
  callVoiceOnly: 'Voice call',
  callAnswer: 'Answer',
  callConnecting: 'Connecting...',
  callOn: 'On a call',
  ringtone: 'Ringtone', tune_drift: 'Drift', tune_bell: 'Bell', tune_pulse: 'Pulse',
  tune_drift_about: 'Soft rising notes', tune_bell_about: 'A classic double ring', tune_pulse_about: 'Low and quiet',
  callMute: 'Mute', callSound: 'Microphone and speaker', microphone: 'Microphone', speaker: 'Speaker',
  callSpeakerPhone: 'Your phone picks the speaker. Use its own sound controls to change it.',
  callMicFailed: 'That microphone could not be used.', callSpeakerFailed: 'That speaker could not be used.',
  callMicGone: 'Your microphone was disconnected. Using {name}.', callMicLost: 'Your microphone was disconnected.',
  callHangUp: 'Hang up',
  callEnded: 'Call ended',
  callFailedLine: 'The call could not connect',
  callUnsupported: 'Calls do not work in this browser.',
  seenAt: 'Seen {time}',
  tickSent: 'Sent', tickRead: 'Read',
  reply: 'Reply', replyingTo: 'Replying to {name}', replyingToYou: 'Replying to yourself', cancelReply: 'Cancel reply',
  resend: 'Send to someone else', resendTitle: 'Send this photo to', resendNotClose: 'Not close yet. Photos open when you both choose to get closer.',
  resendNobody: 'You are not close with anyone else yet. Photos open when you both choose to get closer.',
  sendToMany: 'Send to {n} people', resendDone: 'Photo sent to {name}.', resendDoneMany: 'Photo sent to {n} people.',
  resendStrip: 'Your photos', resendStripHelp: 'Photos you sent are kept on this device only, so you can send them again. Leave removes them.',
  resendThis: 'Send this one', resendNew: 'Choose a new photo', resendRemove: 'Remove from this device', resendTile: 'Photo {n} you sent',
  roomGif: 'Send a GIF to the room', roomGifFor: 'For the room. Milder GIFs only.',
  roomGifsPlay: 'Play GIFs in rooms', roomGifsPlayHelp: 'Off: a GIF in a room stays blurred and still until you tap it. On this device only.',
  quoteYou: 'You', quotePhoto: 'Photo', quoteVoice: 'Voice note', quoteGone: 'A message that is no longer here',
  readReceipts: 'Read receipts',
  voiceCalls: 'Voice calls',
  voiceCallsHelp: 'Let people you are close with call you. Off: nobody can call you and you cannot call.',
  readReceiptsHelp: 'Show "Seen" in close chats. Off: you do not see theirs either.',
  callDone: 'Voice call, {mins} min',
  callMissed: 'Missed call from {name}',
  callNoAnswer: '{name} did not answer',
  callDeclined: '{name} could not take the call',
  callNoMic: 'Allow your microphone to call.',
  callFailed: 'Call could not connect.',
  letter: 'Write a letter', letterHelp: 'A letter takes a few hours to arrive. One at a time.',
  letterPh: 'Dear {name},', letterSend: 'Send letter', letterSent: 'Letter sent. Arrives around {time}.',
  letterRefused: 'Not sent. {why}', noAnswer: 'Drift did not answer. Your words are still here. Try again.',
  letterIn: 'Letter from {name}', letters: 'Letters', noLetters: 'No letters yet.',
  hideGender: 'Hide my gender from strangers',
  hideGenderHelp: 'People see it once you are talking.',
  seoTitle: 'Free chat with strangers',
  seoP: 'Drift is a free chat room for meeting strangers: random chat without registration, on your phone or laptop. Walk in, make a card and say hi. Drift is for adults 18 and over.',
  seoLinks: 'More about Drift',
};

export const GENDERS = { female: 'Woman', male: 'Man', 'non-binary': 'Non-binary', femboy: 'Femboy', couple: 'Couple', other: 'Other' };

// GENDER_LIST is the list behind Other on the card (internal/user/identity.go
// has the same words): each group is the filter its words put a person in.
export const GENDER_LIST = [
  { group: 'female', label: 'Women', words: { woman: 'Woman', 'trans-woman': 'Trans woman', 'cis-woman': 'Cis woman', transfeminine: 'Transfeminine' } },
  { group: 'male', label: 'Men', words: { man: 'Man', 'trans-man': 'Trans man', 'cis-man': 'Cis man', transmasculine: 'Transmasculine' } },
  {
    group: 'non-binary', label: 'Non-binary and more',
    words: { 'non-binary': 'Non-binary', genderqueer: 'Genderqueer', genderfluid: 'Genderfluid', agender: 'Agender', bigender: 'Bigender', 'two-spirit': 'Two-Spirit', questioning: 'Questioning' },
  },
  { group: 'femboy', label: 'Femboys', words: { femboy: 'Femboy' } },
  { group: 'couple', label: 'Couples', words: { 'couple-mf': 'Couple: woman and man', 'couple-ff': 'Couple: two women', 'couple-mm': 'Couple: two men', 'couple-other': 'Couple: other' } },
];

// OWN_WORD_GROUPS are the filters a person's own word may go in.
export const OWN_WORD_GROUPS = { female: 'Women', male: 'Men', 'non-binary': 'Non-binary people' };

export const ORIENTATIONS = {
  straight: 'Straight', gay: 'Gay', lesbian: 'Lesbian', bisexual: 'Bisexual', pansexual: 'Pansexual', queer: 'Queer',
  asexual: 'Asexual', demisexual: 'Demisexual', 'bi-curious': 'Bi-curious', questioning: 'Questioning',
};

export const FLAGS = {
  rainbow: 'Rainbow', trans: 'Trans', bi: 'Bi', pan: 'Pan', lesbian: 'Lesbian', gay: 'Gay men', nonbinary: 'Non-binary', ace: 'Asexual',
  aro: 'Aromantic', genderqueer: 'Genderqueer', genderfluid: 'Genderfluid', agender: 'Agender', bigender: 'Bigender',
};
export const KNOCKS = { anyone: 'Anyone', women: 'Only women', men: 'Only men', members: 'Only members', nobody: 'Nobody right now' };

// REACH says each knocks_from setting as the sentence on top of Tonight.
export const REACH = {
  anyone: 'Anyone can knock on you.',
  women: 'Only women can knock on you.',
  men: 'Only men can knock on you.',
  members: 'Only members can knock on you.',
  nobody: 'Nobody can knock on you. You are off Tonight.',
};
export const REASONS = { spam: 'Spam', harassment: 'Harassment', nudity: 'Nudity', violence: 'Violence', hate: 'Hate', underage: 'Under 18', scam: 'Scam', other: 'Other' };

// HERO_POINTS are the three promises beside the card on a wide screen.
export const HERO_POINTS = ['A private chat opens only when you answer the knock.', 'Photos only when you both agree.', 'No app, nothing to install.'];
// HOME_LINKS are the pages the home page's footer links to, in order.
// web/index.html holds the same list as plain HTML for readers that do not
// run scripts (tools/e2e/unit/homepage.test.mjs keeps the two the same).
export const HOME_LINKS = [
  ['/chat-with-strangers', 'Chat with strangers'], ['/anonymous-chat', 'Anonymous chat'], ['/talk-to-strangers', 'Talk to strangers'],
  ['/random-chat', 'Random chat'], ['/omegle-alternative', 'Omegle alternative'], ['/text-chat', 'Text chat'],
  ['/faces', 'See your face'], ['/terms', 'Terms of Service'], ['/privacy', 'Privacy Policy']];
export const KINDS = { guest: 'Guest', member: 'Member' };
export const STAFF_ROLES = { moderator: 'Moderator', admin: 'Admin' };
export const AUDIT_ACTIONS = {
  remove_message: 'Removed message', remove_media: 'Removed photo', kick: 'Kicked', mute: 'Muted', unmute: 'Unmuted', ban: 'Banned', unban: 'Unbanned',
  set_role: 'Changed role', add_word: 'Added word', remove_word: 'Removed word', dismiss_report: 'Dismissed report',
  auto_hide: 'Hidden by reports', view_media: 'Opened photo', open_room: 'Opened room', rename_room: 'Renamed room', close_room: 'Closed room',
  set_switch: 'Switch', reset_two_step: 'Reset two-step', delete_account: 'Deleted account', restore_account: 'Brought account back',
};

// SWITCHES are the ways in staff can pause during an attack
// (internal/switches), in the order the desk lists them.
export const SWITCHES = {
  signups: { label: 'New accounts', help: 'Create account, and guests saving their card. People already signed up can still sign in.' },
  guests: { label: 'Guest cards', help: 'New guest cards. Guests already inside stay.' },
  photos: { label: 'Photos and voice notes', help: 'New uploads. Photos already sent stay.' },
};

// t is the string for key, with {name}-style placeholders filled from vars.
export const t = (key, vars = {}) => (WORDS[key] ?? key).replace(/\{(\w+)\}/g, (_, k) => vars[k] ?? '');

export const genderLabel = (g) => GENDERS[g] ?? g;

// wordLabel is a gender word as people read it: the list's label, or the
// person's own word as they wrote it.
export const wordLabel = (word) => GENDER_LIST.find((g) => Object.hasOwn(g.words, word))?.words[word] ?? word;

// asSentence turns a server error ("you cannot moderate yourself") into a
// sentence people can read on its own.
export const asSentence = (text) => {
  const s = String(text || '').trim();
  if (!s) return '';
  return `${s[0].toUpperCase()}${s.slice(1)}${/[.!?]$/.test(s) ? '' : '.'}`;
};

// daysText is a number of days as the delete words say it.
const daysText = (days) => (days === 1 ? '1 day' : `${days} days`);

// deleteHelpText is the delete sheet's text. keepDays is how long the
// server keeps a deleted account before it is erased for good
// (DELETED_ACCOUNT_DAYS, sent in hello): when it is set, the sheet says by
// when signing in still brings the account back; 0 keeps it for good, and
// the sheet names no limit.
export const deleteHelpText = (name, keepDays) => t('deleteHelp', {
  name, comeBack: keepDays > 0 ? t('comeBackWithin', { days: daysText(keepDays) }) : t('comeBack'),
});

// deletedText is the note the page shows once the account is deleted,
// with the same limit as the sheet.
export const deletedText = (keepDays) => (keepDays > 0 ? t('deletedWithin', { days: daysText(keepDays) }) : t('deleted'));

// onceHelpText is the line under Open once on the send sheet. The server
// puts the viewer's name on every copy of a still photo, but not on a
// moving GIF (serve in internal/media/service.go), so only a still photo
// may promise the name.
export const onceHelpText = (once, moving) => `${t(once ? 'onceHelp' : 'keepHelp')} ${t(moving ? 'gifNotNamed' : 'copiesNamed')}`;

// genderAge reads "Woman, 25", or "25" for someone who hides their gender.
export const genderAge = (person) => [person.word ? wordLabel(person.word) : genderLabel(person.gender), person.age].filter(Boolean).join(', ');

// orientationText is someone's orientation words, "Lesbian, Queer".
export const orientationText = (person) => (person.orientation ?? []).map((o) => ORIENTATIONS[o] ?? o).join(', ');
