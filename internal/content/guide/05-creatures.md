# Creatures and fights

> Reap, fight, damage, and the keywords you will see first.

## Your battleline

Your creatures stand in one row, the **battleline**. A new creature always
goes on one end of the row, a **flank**. You choose which end. When a creature
leaves, the gap closes. Creatures next to each other are **neighbors**.

## Using a creature

On your turn, each **ready** creature of the active house can do **one** of
these. Then it is exhausted until your next turn.

<kf-ready card="pandulftheprovoker-sanctum" set="windsofexchange"></kf-ready>

- **Reap:** gain 1 Æmber. Then do its **After Reap:** ability, if it has one.
- **Fight:** pick one enemy creature. Each deals damage to the other equal to
  its **power**. If your creature survives, do its **After Fight:** ability.
- **Action:** do its **Action:** ability, if it has one.

You can fight only if your opponent has a creature. Your opponent's creatures
never fight back on your turn except when you attack them.

## Damage and destroyed

- **Power** is the number on the left of the creature. It is both how hard it
  hits and how much damage it can take.
- Put damage tokens <kf-icon name="token/damage-1" alt="1 damage"></kf-icon> <kf-icon name="token/damage-3" alt="3 damage"></kf-icon> <kf-icon name="token/damage-5" alt="5 damage"></kf-icon>
  on a creature when it takes damage. Damage **stays** from
  turn to turn, until something heals it.
- When a creature has damage equal to or more than its power, it is
  **destroyed**. It goes to its owner's discard pile.
- **Armor** <kf-icon name="token/armor" alt="Armor"></kf-icon> (the shield number on the right) stops that much damage each turn.
  It comes back at the start of every turn.

> **Example:** your 5-power creature fights a 3-power creature with 1 armor.
> Your creature deals 5; armor stops 1, so 4 damage — the enemy is destroyed.
> The enemy deals 3 to yours. Yours survives with 3 damage, and its After
> Fight: ability happens.

## Captured Æmber

Some creatures **capture** Æmber: they take it from your opponent's pool and
put it on the creature <kf-icon name="token/aember" alt="Æmber"></kf-icon>. It is not in your pool, so you cannot forge with it.
But your opponent cannot either. When the creature leaves play, **the Æmber on
it goes to your opponent**. Kill a creature with captured Æmber to get the
Æmber back.

## The keywords you will see first

| Keyword           | What it does                                                                     |
| ----------------- | -------------------------------------------------------------------------------- |
| **Taunt**         | Enemies cannot attack this creature's neighbors. They have to go through it.     |
| **Elusive**       | The first time it is attacked each turn, no one takes fight damage.              |
| **Skirmish**      | When it attacks, it takes no damage back.                                        |
| **Assault (X)**   | When it attacks, it deals X damage to the target before the fight.               |
| **Hazardous (X)** | When it is attacked, it deals X damage to the attacker before the fight.         |
| **Poison**        | Any fight damage it deals destroys the creature.                                 |
| **Deploy**        | You can put it anywhere in your battleline, not only on a flank.                 |
| **Alpha**         | You can play it only if you have not played, used or discarded a card this step. |
| **Omega**         | After you play it, stop: you play, use and discard nothing more this turn.       |
| **Invulnerable**  | It cannot be dealt damage or destroyed.                                          |

## Counters you will see

| Counter                                                    | What it does                                                                             |
| ---------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| <kf-icon name="token/stun" alt=""></kf-icon> **Stun**      | The next time you would use it, it does nothing: exhaust it and remove the stun instead. |
| <kf-icon name="token/ward" alt=""></kf-icon> **Ward**      | The next time it would be damaged, destroyed or leave play, remove the ward instead.     |
| <kf-icon name="token/enrage" alt=""></kf-icon> **Enrage**  | When you use it, it must fight if it can. The counter goes away after it fights.         |
| <kf-icon name="token/power" alt=""></kf-icon> **+1 power** | Adds 1 power. It stays.                                                                  |
