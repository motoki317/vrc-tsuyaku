# Glossary

The glossary helps the app recognize and translate names, such as avatar names.

## Add a name

In Settings → Glossary, add a word in each language. For example, pair Japanese 桔梗 with English “Kikyo” and enter ききょう as the [kana reading](#kana-reading). The same entry works when translating back into Japanese.

![A glossary entry that pairs 桔梗, read ききょう, with Kikyo](../assets/glossary.png)

Test each entry in a sentence that uses the word in another sense. For example, 真冬 → “Mafuyu” can turn 真冬の朝 (a midwinter morning) into “Mafuyu’s morning”. If an entry changes unintended sentences, remove it or clear its kana reading.

Remove all entries before downgrading to version 0.2.0 or older, because those versions show a settings error when the glossary is not empty.

## Languages and words

Each entry pairs two words with their languages. It applies to either flow when the spoken and translation languages match the pair, in either order.

Recognition favors the spoken word, the transcript uses the entry’s spelling, and translation uses the other word. In English, words that sound alike also match: with an entry for “Selestia”, a heard “Celestia” becomes “Selestia”. In synthetic-voice tests, registered names came out right in about two of three sentences.

## Kana reading

Kana reading is optional for Japanese entries. Use it for words written in kanji or Latin letters. Recognition favors both the kana reading and the word. When it hears the reading, the transcript uses the word’s spelling.
