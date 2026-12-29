# Smart Campaign Composer

The language of the system that turns a marketer's request in natural language into a target audience and messages, submits them for approval and shows the sending live. The screen is in Turkish; the Turkish term for the screen is given in parentheses.

## Language

**Marketer** (Pazarlamacı):
The person who writes the brief, and reviews and approves the campaign.
_Avoid_: User, operator

**Person** (Kişi):
A customer a campaign can target, with contact details and **Permission**s on record.
_Avoid_: User

**Brief** (Brief):
The text in which the **Marketer** describes the campaign request in natural language.
_Avoid_: Prompt, request

**Campaign** (Kampanya):
The whole that starts from a **Brief**, consists of a **Segment rule** and the content for each channel, and is sent once approved.

**Segment rule** (Segment kuralı):
The structured conditions that define which **People** are targeted.
_Avoid_: Query, filter

**Attempt** (Deneme):
One run of preparing the **Segment rule** of a **Campaign**. Only one runs at a time, and it has a time limit; a campaign whose attempt ended without a result is interrupted (Yarıda kaldı).

**Mock LLM** (Mock LLM):
The stand-in for Claude that recognizes a few patterns of a **Brief** and never guesses.

**Channel** (Kanal):
The way a message is delivered: SMS or email.

**Permission** (İzin):
A **Person**'s consent to receive messages on a particular **Channel**. It is separate for each channel and can be withdrawn.
_Avoid_: Approval (confused with campaign approval)

**Reachable person** (Ulaşılabilir kişi):
A **Person** with a **Permission** for at least one **Channel**.

**Approval** (Onay):
The **Marketer**'s decision that the **Campaign** be sent.
_Avoid_: Permission

**Recipient list** (Alıcı listesi):
The **People** who match the **Segment rule** and have given **Permission** for the **Channel**, fixed at the moment of **Approval**.
_Avoid_: Audience, segment

**Message** (Mesaj):
The single delivery of a **Campaign** to a **Person** on a **Channel**. There is only one message for these three.
_Avoid_: Notification, post

**Uncertain message** (Belirsiz mesaj):
A **Message** for which it is not known whether it reached the provider. Different from a failed message.

**Clarifying question** (Netleştirme sorusu):
The question the **Marketer** gets when the **Brief** has several meanings, lacks something or contradicts itself. Claude chooses what it is about; the system writes the sentence.

**Option** (Seçenek):
An answer to a **Clarifying question** that Claude offers. The **Marketer** may write an answer of their own instead (Başka bir cevap); only that counts as their words.

**Round** (Tur):
All questions asked at once, with their answers. There are at most two; after them the **Brief** has to be written again (Brief yeniden yazılmalı).

**Default** (Varsayılan):
A value the **Brief** does not state, used without asking because it carries no risk, and clearly shown to the **Marketer**.
_Avoid_: Assumption, guess

**Version** (Sürüm):
The segment and content of a **Campaign** at a particular moment. An **Approval** is valid for a single version.

**Stopping** (Durdurma):
Preventing the **Message**s of an approved **Campaign** that have not been sent yet from being sent.
_Avoid_: Recall
