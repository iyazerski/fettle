package main

// T is the script, in seconds. Scene 1 fixes an email in Mail, scene 2
// translates a chat reply, and scene 3 dictates one.
var T = struct {
	s1, s2, s3 [2]float64
	end        float64

	// Scene 1: Mail.
	typeA, typeB, underline, panel1, replace1 float64

	// Scene 2: #madrid-launch.
	type2A, type2B, selectAll, summon2, translate, stream, streamEnd, replace2, send2 float64

	// Scene 3: a direct message.
	openDM, summon3, listen, stop, landed, fix3, fixed3, replace3, send3 float64
}{
	s1: [2]float64{0, 9.2}, s2: [2]float64{9.2, 18.6}, s3: [2]float64{18.6, 29.2},
	end: 29.6,

	typeA: 0.5, typeB: 3.2, underline: 3.7, panel1: 4.9, replace1: 7.6,

	type2A: 9.7, type2B: 11.3, selectAll: 11.8, summon2: 12.4, translate: 13.4,
	stream: 13.8, streamEnd: 14.8, replace2: 16.4, send2: 17.3,

	openDM: 19.1, summon3: 19.8, listen: 20.8, stop: 24.4, landed: 25.0,
	fix3: 25.8, fixed3: 26.3, replace3: 27.2, send3: 27.8,
}

const (
	mailSource = "Hi Sarah, the report will be ready in friday. Me and the team has been working on it all week, so it should be much more better than the last one. Let me know if you have any question."
	mailFixed  = "Hi Sarah, the report will be ready on Friday. The team and I have been working on it all week, so it should be much better than the last one. Let me know if you have any questions."

	chatIncoming = "¡Hola! ¿Podrías enviar el contrato actualizado mañana por la mañana? Gracias."
	chatReply    = "Sure! I'll send the updated contract tomorrow morning. Have a great weekend."
	chatSpanish  = "¡Claro! Enviaré el contrato actualizado mañana por la mañana. ¡Que tengas un buen fin de semana!"

	dmIncoming = "Hey! Quick update on the v2.0 release before standup?"
	dmClean    = "Hey Alex, we just shipped v2.0 and fixed the slow startup bug. We're ready to roll out on Monday."
)

// spoken is what the user says in scene 3, word by word. Fillers are
// marked so the caption can mute them.
var spoken = []struct {
	word   string
	filler bool
}{
	{"Um,", true}, {"so", true}, {"hey", false}, {"Alex,", false}, {"we,", true}, {"we", false},
	{"just", false}, {"shipped", false}, {"v2.0", false}, {"and,", false}, {"uh,", true},
	{"fixed", false}, {"the", true}, {"the", false}, {"slow", false}, {"startup", false}, {"bug.", false},
	{"We're,", false}, {"like,", true}, {"ready", false}, {"to", false}, {"roll", false}, {"out", false},
	{"on", false}, {"Monday.", false},
}
