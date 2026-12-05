# Using cards

> Reap, fight, use artifacts, and the keywords you will see first.

<!-- description: How KeyForge creatures reap, fight and use actions, how the
battleline and its flanks work, how to use artifacts, and the first keywords you
will see. -->

## Your battleline

Your creatures stand in one row, the **battleline**. A new creature always
goes on one end of the row, a **flank**. You choose which end. When a creature
leaves, the gap closes. Creatures next to each other are **neighbors**.

<kf-scene name="battleline"></kf-scene>

## Using a creature

On your turn, each **ready** creature of the active house can do **one** of
these. Then it is exhausted until your next turn.

<kf-ready card="pandulftheprovoker-sanctum" set="windsofexchange"></kf-ready>

- **Reap:** gain 1 Æmber. Then do its **After Reap:** ability, if it has one.
- **Fight:** pick one enemy creature and trade damage. See below.
- **Action:** do its **Action:** ability, if it has one.

## Fighting

<kf-scene name="fight"></kf-scene>

To fight, exhaust a ready creature of the active house and choose an enemy
creature. Both creatures deal damage equal to their **power** to each other,
at the same time. If your creature survives, do its **After Fight:**
ability.

A creature with a **Destroyed:** ability does it when it is destroyed, before
it goes to the discard pile. The player who controls it gets the effect, even
on your turn: when your Headhunter destroys Dust Imp, your opponent gains 2
Æmber. Think twice before you fight a creature like that.

You can fight only if your opponent has a creature. Your opponent's creatures
never fight back on your turn except when you attack them.

### Example: two fights in one turn

<kf-cards ids="headhunter-brobnar,dustimp-dis,anger-brobnar,suspendamander-dis" captions="Headhunter: 5 power,Dust Imp: 2 power,Anger,Suspendamander: 4 power and 1 armor"></kf-cards>

1. **First fight.** Headhunter fights Dust Imp, as in the picture above.
   Headhunter survives with 2 damage, so you gain 1 Æmber from its After
   Fight: ability.
2. **Play Anger.** It readies Headhunter, and Headhunter fights again.
3. **Second fight.** Headhunter fights Suspendamander. Headhunter still deals
   5 damage: damage does not lower power. Armor stops 1, so Suspendamander
   takes 4 and is destroyed. Headhunter takes 4 more damage. With 6 damage
   and 5 power, it is destroyed too. It did not survive, so its After Fight:
   ability does not happen.

## Using an artifact

<kf-cards ids="libraryofbabble-logos,mightyjavelin-brobnar" captions="Action: on a Logos turn,Omni: on any turn"></kf-cards>

An artifact stays in play behind your battleline. You use it the same way as
a creature: exhaust it and do its ability. An artifact cannot reap or fight.

- **Action:** works only when the artifact's house is the active house.
- **Omni:** works on any turn, whatever house you chose.
- Some artifacts destroy themselves as part of their ability, such as Mighty
  Javelin. You still exhaust it to use it.

## Damage and destroyed

- **Power** is the number on the left of the creature. It is both how hard it
  hits and how much damage it can take. Damage does not lower power: a
  damaged creature still hits as hard.
- Put damage tokens <kf-icon name="token/damage-1" alt="1 damage"></kf-icon> <kf-icon name="token/damage-3" alt="3 damage"></kf-icon> <kf-icon name="token/damage-5" alt="5 damage"></kf-icon>
  on a creature when it takes damage. Damage **stays** from
  turn to turn, until something heals it.
- When a creature has damage equal to or more than its power, it is
  **destroyed**. It goes to its owner's discard pile.
- **Armor** <kf-icon name="token/armor" alt="Armor"></kf-icon> (the shield number on the right) stops that much damage each turn.
  It comes back at the start of every turn.

## Captured Æmber

Some creatures **capture** Æmber: they take it from your opponent's pool and
put it on the creature <kf-icon name="token/aember" alt="Æmber"></kf-icon>. It is not in your pool, so you cannot forge with it.
But your opponent cannot either. When the creature leaves play, **the Æmber on
it goes to your opponent**. Kill a creature with captured Æmber to get the
Æmber back.

## The keywords you will see first

| Keyword           | What it does                                                                                                              |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------- |
| **Taunt**         | Enemies cannot attack this creature's neighbors, unless they also have Taunt.                                             |
| **Elusive**       | The first time it is attacked each turn, no one takes fight damage.                                                       |
| **Skirmish**      | When it attacks, it takes no damage back.                                                                                 |
| **Assault (X)**   | When it attacks, it deals X damage to the target before the fight.                                                        |
| **Hazardous (X)** | When it is attacked, it deals X damage to the attacker before the fight. If that destroys the attacker, no fight happens. |
| **Poison**        | Any fight damage it deals destroys the creature.                                                                          |
| **Deploy**        | You can put it anywhere in your battleline, not only on a flank.                                                          |
| **Alpha**         | You can play it only if you have not played, used or discarded a card this step.                                          |
| **Omega**         | After you play it, the step ends: you play, use and discard nothing more this turn.                                       |
| **Invulnerable**  | It cannot be dealt damage or destroyed.                                                                                   |

## Counters you will see

| Counter                                                    | What it does                                                                             |
| ---------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| <kf-icon name="token/stun" alt=""></kf-icon> **Stun**      | The next time you would use it, it does nothing: exhaust it and remove the stun instead. |
| <kf-icon name="token/ward" alt=""></kf-icon> **Ward**      | The next time it would be damaged, destroyed or leave play, remove the ward instead.     |
| <kf-icon name="token/enrage" alt=""></kf-icon> **Enrage**  | When you use it, it must fight if it can. The counter goes away after it fights.         |
| <kf-icon name="token/power" alt=""></kf-icon> **+1 power** | Adds 1 power. It stays.                                                                  |
