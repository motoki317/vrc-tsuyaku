# Glossary

The glossary helps the app recognize and translate names, such as avatar names.

## Add a name

In Settings → Glossary, add a word in each language. For example, pair Japanese 桔梗 with English “Kikyo” and enter ききょう as the [kana reading](#kana-reading). The same entry works when translating back into Japanese.

![A glossary entry that pairs 桔梗, read ききょう, with Kikyo](../assets/glossary.png)

Test a sentence that uses the same word in another sense. For example, an entry for 真冬 → “Mafuyu” can turn 真冬の朝 (a midwinter morning) into “Mafuyu’s morning”. If an entry changes unintended sentences, remove it or clear its kana reading.

Before downgrading to version 0.2.0 or older, remove all entries. Those versions show a settings error when the glossary is not empty.

## Languages and words

Each entry pairs two words with their languages and stays on your PC. The entry applies to either flow when the spoken and translation languages match the pair in either order.

Recognition favors the spoken word. The transcript uses the entry’s spelling, and translation uses the word in the other language. For English, a similar sound can match: “Celestia” can become “Selestia”. In a synthetic voice test, about two in three sentences recognized the name correctly with the glossary, compared to one in three without it.

## Kana reading

Kana reading is optional for Japanese entries. Use it for words written in kanji or Latin letters. Recognition favors both the kana reading and the word. When it hears the reading, the transcript uses the word’s spelling.
