from dataclasses import dataclass
from functools import lru_cache
from time import perf_counter


DIRECTIONS = ("up", "right", "down", "left")
WIN = 10_000
DRAW = -50
DEFAULT_TAIL_WEIGHT = 2.5


@dataclass(frozen=True, slots=True)
class Snake:
    body: tuple[int, ...]
    health: int

    @property
    def head(self):
        return self.body[0]


@dataclass(frozen=True, slots=True)
class Move:
    direction: int
    snake: Snake | None
    body_mask: int = 0
    food: int = 0


class Grid:
    def __init__(self, width, height, wrapped):
        self.width = width
        self.wrapped = wrapped
        self.size = width * height
        self.bits = tuple(1 << cell for cell in range(self.size))
        self.full = (1 << self.size) - 1
        self.left = sum(self.bits[::width])
        self.right = self.left << (width - 1)
        self.checkerboard = self.mask(
            y * width + x for y in range(height) for x in range(width) if (x + y) % 2 == 0
        )
        self.top_shift = width * (height - 1)
        neighbors = []
        for y in range(height):
            for x in range(width):
                adjacent = []
                for dx, dy in ((0, 1), (1, 0), (0, -1), (-1, 0)):
                    nx, ny = x + dx, y + dy
                    if wrapped:
                        adjacent.append(ny % height * width + nx % width)
                    elif 0 <= nx < width and 0 <= ny < height:
                        adjacent.append(ny * width + nx)
                    else:
                        adjacent.append(-1)
                neighbors.append(tuple(adjacent))
        self.neighbors = tuple(neighbors)

    def expand(self, cells):
        east = (cells & ~self.right) << 1
        west = (cells & ~self.left) >> 1
        adjacent = east | west | (cells << self.width) | (cells >> self.width)
        if self.wrapped:
            adjacent |= ((cells & self.right) >> (self.width - 1))
            adjacent |= ((cells & self.left) << (self.width - 1))
            adjacent |= ((cells & ((1 << self.width) - 1)) << self.top_shift)
            adjacent |= cells >> self.top_shift
        return adjacent & self.full

    def mask(self, cells):
        result = 0
        for cell in cells:
            result |= self.bits[cell]
        return result


@lru_cache(maxsize=16)
def grid_for(width, height, wrapped):
    return Grid(width, height, wrapped)


class SearchExpired(Exception):
    pass


class Strategy:
    def __init__(self, grid, hazards, hazard_damage, constrictor, deadline, tail_weight=0):
        self.grid = grid
        self.hazards = hazards
        self.hazard_damage = hazard_damage
        self.constrictor = constrictor
        self.deadline = deadline
        self.tail_weight = 0 if constrictor else tail_weight
        self.positions = {}
        self.evaluations = {}
        self.move_cache = {}
        self.body_masks = {}

    def remaining_mask(self, snake):
        mask = self.body_masks.get(snake.body)
        if mask is None:
            mask = self.grid.mask(snake.body[:-1])
            self.body_masks[snake.body] = mask
        return mask

    def moves(self, snake, food):
        grid = self.grid
        nearby_food = food & grid.expand(grid.bits[snake.head])
        key = (snake, nearby_food)
        if key in self.move_cache:
            return self.move_cache[key]
        remaining_body = snake.body[:-1]
        body_mask = self.remaining_mask(snake)
        dead = None
        moves = []
        for direction, cell in enumerate(grid.neighbors[snake.head]):
            if cell < 0:
                dead = Move(direction, None)
                continue
            bit = grid.bits[cell]
            eaten = food & bit
            health = 100 if eaten else snake.health - 1
            if not eaten and self.hazards & bit:
                health -= self.hazard_damage
            if health <= 0:
                dead = Move(direction, None)
                continue
            body = (cell,) + remaining_body
            occupied = body_mask
            if eaten:
                body += (body[-1],)
                if len(body) == 2:
                    occupied |= bit
            moves.append(Move(direction, Snake(body, health), occupied, eaten))
        if dead is not None:
            moves.append(dead)
        result = tuple(moves)
        self.move_cache[key] = result
        return result

    def resolve(self, ours, theirs):
        a, b = ours.snake, theirs.snake
        occupied = ours.body_mask | theirs.body_mask
        a_alive = a is not None and not occupied & self.grid.bits[a.head]
        b_alive = b is not None and not occupied & self.grid.bits[b.head]
        if a is not None and b is not None and a.head == b.head:
            a_alive = a_alive and len(a.body) > len(b.body)
            b_alive = b_alive and len(b.body) > len(a.body)
        a = a if a_alive else None
        b = b if b_alive else None
        if self.constrictor:
            a, b = self.grow(a), self.grow(b)
        return a, b

    @staticmethod
    def grow(snake):
        if snake is None:
            return None
        body = snake.body
        if len(body) == 1 or body[-1] != body[-2]:
            body += (body[-1],)
        return Snake(body, 100)

    def blocked(self, snakes):
        blocked = 0
        for snake in snakes:
            blocked |= self.remaining_mask(snake)
        return blocked

    def access(self, snake, free, food):
        grid = self.grid
        if snake.health <= self.hazard_damage + 1:
            free &= ~(self.hazards & ~food)
        frontier = grid.bits[snake.head]
        seen = frontier
        while frontier:
            yield frontier
            frontier = grid.expand(frontier) & free & ~seen
            seen |= frontier

    def evaluate(self, a, b, food):
        key = (a, b, food)
        if key in self.evaluations:
            return self.evaluations[key]
        grid = self.grid
        free = grid.full ^ self.blocked((a, b))
        tail_weight = self.pursuit_weight(a)
        tail_target = 0
        if tail_weight:
            tail = grid.bits[b.body[-1]]
            tail_target = tail if free & tail else grid.expand(tail) & free
        tail_bonus = 0
        a_layers, b_layers = self.access(a, free, food), self.access(b, free, food)
        a_size = b_size = a_region = b_region = claimed = 0
        a_food = b_food = grid.size + 1
        a_exits = b_exits = 0
        distance = 0
        length_diff = len(a.body) - len(b.body)
        while True:
            a_layer = next(a_layers, 0)
            b_layer = next(b_layers, 0)
            union = a_layer | b_layer
            if not union:
                break
            a_size += a_layer.bit_count()
            b_size += b_layer.bit_count()
            a_new, b_new = a_layer & ~claimed, b_layer & ~claimed
            a_region |= a_new if length_diff > 0 else a_new & ~b_new
            b_region |= b_new if length_diff < 0 else b_new & ~a_new
            claimed |= union
            if a_layer & food and distance < a_food:
                a_food = distance
            if b_layer & food and distance < b_food:
                b_food = distance
            if a_layer & tail_target:
                tail_bonus = 12 * tail_weight / (1 + distance)
                tail_target = 0
            if distance == 1:
                shared = a_layer & b_layer
                a_exits = (a_layer & ~shared if length_diff <= 0 else a_layer).bit_count()
                b_exits = (b_layer & ~shared if length_diff >= 0 else b_layer).bit_count()
            distance += 1
        a_territory, b_territory = a_region.bit_count(), b_region.bit_count()
        score = (
            0.9 * (a_territory - b_territory)
            + 0.16 * (a_size - b_size)
            + 3 * (a_exits - b_exits)
            + 6 * (max(0, 2 - b_exits) - max(0, 2 - a_exits))
            + 6 * max(-6, min(6, length_diff)) + 2 * length_diff
            + self.escape_risk(b, b_region, b_territory) - self.escape_risk(a, a_region, a_territory)
            + self.condition(a, a_size, a_food, food)
            - self.condition(b, b_size, b_food, food)
            + tail_bonus
        )
        self.evaluations[key] = score
        return score

    def pursuit_weight(self, snake):
        return self.tail_weight * max(0, min(1, (snake.health - 20) / 30))

    def tail_entry(self, a, b, our_moves, their_moves):
        if not self.pursuit_weight(a):
            return None
        tail = b.body[-1]
        if self.remaining_mask(b) & self.grid.bits[tail]:
            return None
        for move in our_moves:
            if move.snake is not None and move.snake.head == tail:
                if all(self.resolve(move, other)[0] is not None for other in their_moves):
                    return move.direction
        return None

    def escape_risk(self, snake, region, territory):
        length = len(snake.body)
        if not self.grid.wrapped:
            light = (region & self.grid.checkerboard).bit_count()
            territory = min(territory, 2 * min(light, territory - light) + 1)
        shortage = max(0, length + 4 - territory)
        tail_reachable = bool(region & self.grid.bits[snake.body[-1]])
        if tail_reachable and not self.constrictor:
            return 1.5 * shortage
        return 4 * shortage

    def condition(self, snake, area, food_distance, food):
        shortage = max(0, len(snake.body) + 2 - area)
        score = -min(100, shortage * 6)
        if not self.constrictor:
            score -= 1.7 * max(0, 45 - snake.health)
            if food:
                score -= min(32, food_distance) * (0.45 + max(0, 36 - snake.health) * 0.055)
                if food_distance > snake.health:
                    score -= 35
        if self.hazards & self.grid.bits[snake.head]:
            score -= self.hazard_damage * 0.45
        return score

    def fallback(self, ours, opponents, food):
        grid = self.grid
        blocked = self.blocked(opponents)
        threats = {}
        for opponent in opponents:
            for move in self.moves(opponent, food):
                if move.snake is not None:
                    head, length = move.snake.head, len(move.snake.body)
                    threats[head] = max(threats.get(head, 0), length)
        best = -float("inf")
        direction = 0
        for move in self.moves(ours, food):
            snake = move.snake
            if snake is None:
                continue
            head = grid.bits[snake.head]
            if head & (blocked | move.body_mask):
                continue
            free = grid.full ^ (blocked | grid.mask(snake.body[:-1]))
            area = 0
            remaining_food = food & ~move.food
            food_distance = grid.size + 1
            for distance, layer in enumerate(self.access(snake, free, remaining_food)):
                area += layer.bit_count()
                if layer & remaining_food and distance < food_distance:
                    food_distance = distance
            score = area + self.condition(snake, area, food_distance, remaining_food)
            score += 2.5 * (grid.expand(head) & free).bit_count()
            if threats.get(snake.head, 0) >= len(snake.body):
                score -= 1_000
            if score > best:
                best, direction = score, move.direction
        return direction

    def search(
        self, a, b, food, depth, ply=0, preferred=None,
        lower_bound=-float("inf"), upper_bound=float("inf"),
    ):
        if perf_counter() >= self.deadline:
            raise SearchExpired
        key = (a, b, food, ply, depth)
        if ply:
            entry = self.positions.get(key)
            if entry is not None:
                score, direction, bound = entry
                if (bound == "exact" or (bound == "lower" and score >= upper_bound)
                        or (bound == "upper" and score <= lower_bound)):
                    return score, direction
                if bound == "lower":
                    preferred = direction
            previous = self.positions.get((a, b, food, ply, depth - 1))
            if preferred is None and previous is not None and previous[2] != "upper":
                preferred = previous[1]
        our_moves = self.moves(a, food)
        their_moves = self.moves(b, food)
        tail_direction = None if ply else self.tail_entry(a, b, our_moves, their_moves)
        if tail_direction is not None:
            our_moves = sorted(
                our_moves, key=lambda move: (move.direction != tail_direction, move.direction != preferred)
            )
        elif preferred is not None:
            our_moves = sorted(our_moves, key=lambda move: move.direction != preferred)
        best, direction = -float("inf"), our_moves[0].direction
        for ours in our_moves:
            alpha = max(lower_bound, best)
            worst = float("inf")
            for theirs in their_moves:
                if perf_counter() >= self.deadline:
                    raise SearchExpired
                next_a, next_b = self.resolve(ours, theirs)
                next_food = food & ~(ours.food | theirs.food)
                if next_a is None or next_b is None:
                    if next_a is not None:
                        value = WIN - ply
                    elif next_b is not None:
                        value = -WIN + ply
                    else:
                        value = DRAW
                elif depth == 1:
                    value = self.evaluate(next_a, next_b, next_food)
                else:
                    value, _ = self.search(
                        next_a, next_b, next_food, depth - 1, ply + 1,
                        lower_bound=alpha, upper_bound=min(worst, upper_bound),
                    )
                worst = min(worst, value)
                if worst <= alpha:
                    break
            if ours.direction == tail_direction and abs(worst) < WIN / 2 and worst != DRAW:
                worst += 10 * self.pursuit_weight(a)
            if worst > best:
                best, direction = worst, ours.direction
            if best >= WIN - ply:
                break
            if best >= upper_bound:
                break
        if ply:
            if best <= lower_bound:
                bound = "upper"
            elif best >= upper_bound:
                bound = "lower"
            else:
                bound = "exact"
            self.positions[key] = best, direction, bound
        return best, direction


def choose_move(payload, received_at=None, *, tail_weight=DEFAULT_TAIL_WEIGHT):
    if received_at is None:
        received_at = perf_counter()
    game, board, you = payload["game"], payload["board"], payload["you"]
    rules = game.get("ruleset", {})
    ruleset = rules.get("name", "standard")
    map_name = game.get("map", "standard")
    width = board["width"]
    grid = grid_for(width, board["height"], "wrapped" in (ruleset + " " + map_name))

    def point(cell):
        return cell["y"] * width + cell["x"]

    def snake(data):
        return Snake(tuple(map(point, data["body"])), data["health"])

    ours = snake(you)
    opponents = [snake(other) for other in board["snakes"] if other["id"] != you["id"]]
    food = grid.mask(map(point, board["food"]))
    timeout = game.get("timeout", 500)
    deadline = received_at + min(0.200, timeout / 1000 * 0.40)
    strategy = Strategy(
        grid,
        grid.mask(map(point, board.get("hazards", []))),
        rules.get("settings", {}).get("hazardDamagePerTurn", 0),
        "constrictor" in (ruleset + " " + map_name),
        deadline,
        tail_weight,
    )
    direction = strategy.fallback(ours, opponents, food)
    if len(opponents) == 1:
        for depth in range(1, 11):
            try:
                score, direction = strategy.search(ours, opponents[0], food, depth, preferred=direction)
            except SearchExpired:
                break
            if abs(score) >= WIN - depth:
                break
    return DIRECTIONS[direction]
