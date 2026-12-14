"""Builds catalog/interview-prep.json, the import file for POST /api/v1/catalog/import.

Run: python3 catalog/build.py
Sources: hub.la combo (DSA, Top 10 LeetCodes, System Design), roadmap.sh (DSA, system
design, frontend, backend, React), NeetCode 150, Hello Interview, Grind 75 / Tech
Interview Handbook, Beyond CTCI, DDIA, System Design Interview vols 1-2, GreatFrontEnd,
StaffEng, plus official docs.
"""

import json
import pathlib
import random
import re

from questions import QUESTIONS

# ---------- resources ----------
HI = "https://www.hellointerview.com/learn/"
AZ = "https://learn.microsoft.com/en-us/azure/architecture/patterns/"
NEETCODE = "https://neetcode.io/roadmap"


def hi(path, title, kind="reading"):
    return {"title": f"Hello Interview: {title}", "kind": kind, "url": HI + path}


def az(slug, title):
    return {"title": f"Azure cloud design patterns: {title}", "kind": "reading", "url": AZ + slug}


def web(title, url, kind="reading", segment=None):
    r = {"title": title, "kind": kind, "url": url}
    if segment:
        r["segment"] = segment
    return r


def book(title, segment):
    return {"title": title, "kind": "reading", "segment": segment}


def ddia(segment):
    return book("Designing Data-Intensive Applications", segment)


def xu1(segment):
    return book("System Design Interview Vol. 1 (Alex Xu)", segment)


def xu2(segment):
    return book("System Design Interview Vol. 2 (Alex Xu)", segment)


def video(title, segment):
    return {"title": title, "kind": "video", "segment": segment}


# hub.la combo: one resource per course module. Minutes are the sum of the lessons listed
# in the segment, as shown on hub.la. Every hub.la link is primary: a concept split across
# modules (or with a 10 LeetCodes walkthrough) should offer all of its lessons in Learn.
HUB = "https://app.hub.la/m/P0yyewR9nMptKS9XN9YK/s/"
HUB_MODULES = {
    ("Estruturas de Dados e Algoritmos", "Estruturas de dados"): "AxB80ZGlMfz6",
    ("Estruturas de Dados e Algoritmos", "Preparo Para Entrevistas"): "PwkUDG4TrKiU",
    ("Estruturas de Dados e Algoritmos", "Arrays"): "sn3B150ZoJsF",
    ("Estruturas de Dados e Algoritmos", "Strings"): "6EHITXdhzqTU",
    ("Estruturas de Dados e Algoritmos", "Linked Lists"): "12uRcdoc6G09",
    ("Estruturas de Dados e Algoritmos", "Sorting"): "YIpExt0nCGFs",
    ("Estruturas de Dados e Algoritmos", "Binários"): "gnGm6x94dQOu",
    ("Estruturas de Dados e Algoritmos", "Binary Trees"): "WgXxQjSUaVMZ",
    ("Estruturas de Dados e Algoritmos", "Grafos"): "FryZrxaEWlWG",
    ("Estruturas de Dados e Algoritmos", "Stack"): "rZeXgLb5lSdf",
    ("Estruturas de Dados e Algoritmos", "Heap"): "ijRVhPeEklXN",
    ("Estruturas de Dados e Algoritmos", "LeetCode"): "relYwgN6ZG9J",
    ("Estruturas de Dados e Algoritmos", "Módulo Bônus"): "0UCVpji7EaiM",
    ("Os 10 LeetCodes", "Os 10 LeetCodes que mais caem em entrevistas"): "PNyYNiGOwHYE",
    ("System Design", "Intro"): "YC5irrjpqkgV",
    ("System Design", "Bancos de Dados (SQL)"): "HrnOmRsXe4kJ",
    ("System Design", "NoSQL"): "gziyWxEasXOr",
    ("System Design", "Queues (Filas)"): "CIdraiUbgNs5",
    ("System Design", "Load Balancers"): "jwfLGhLYOceQ",
    ("System Design", "API Gateway"): "X33lC4c9TnVn",
    ("System Design", "Networking"): "HCPwrJCetjck",
    ("System Design", "Auth"): "fSSrbnJdqGYo",
    ("System Design", "DNS"): "uvZM3TSTQQke",
    ("System Design", "Sequencer"): "crvSAUrx28oB",
    ("System Design", "Blob Store"): "rius0R5HkcoL",
    ("System Design", "Cache"): "ZKnZjpEmcKHH",
    ("System Design", "CDN"): "xzGTYHrf7CG2",
    ("System Design", "Conceitos Adicionais e Padrões de Arquitetura"): "vlPwKTIFKuwz",
    ("System Design", "Microsserviços e Monolitos"): "FtyPYNsrDLjJ",
    ("System Design", "Requisitos e Estimativas"): "fCesouELBp2z",
    ("System Design", "Deploys e Escalabilidade"): "ZVQyLIszGYJB",
    ("System Design", "Preparação Para Entrevistas"): "W9czcnPr8GVx",
    ("System Design", "Entrevistas na Prática"): "V3aj1VAVfUzA",
    ("System Design", "Bônus: Mock Interviews"): "c7xNYxQqUUR8",
}


def hub(course, module, lessons, minutes):
    return {"title": f"hub.la {course}: {module}", "kind": "video", "url": HUB + HUB_MODULES[(course, module)],
            "segment": lessons, "segment_minutes": minutes, "is_primary": True}


def hub_dsa(module, lessons, minutes):
    return hub("Estruturas de Dados e Algoritmos", module, lessons, minutes)


def hub_top10(lessons, minutes):
    return hub("Os 10 LeetCodes", "Os 10 LeetCodes que mais caem em entrevistas", lessons, minutes)


def hub_sd(module, lessons, minutes):
    return hub("System Design", module, lessons, minutes)


def kleppmann(segment):
    return video("Distributed Systems lecture series (Martin Kleppmann, Cambridge)", segment)


def neetcode(pattern, problems):
    return {
        "title": "NeetCode 150",
        "kind": "practice",
        "url": NEETCODE,
        "segment": f"{pattern}: {', '.join(problems)}",
    }


def gfe(path, title, kind="practice"):
    return {"title": f"GreatFrontEnd: {title}", "kind": kind, "url": "https://www.greatfrontend.com/" + path}


# ---------- catalog ----------
AREAS = [
    # Weights follow the interview plan: DSA and system design first, then AI-assisted
    # coding and behavioral; the rest keeps moving in the background.
    {"name": "Data structures and algorithms", "weight": 1.2},
    {"name": "System design", "weight": 1.3},
    {"name": "Distributed systems", "weight": 0.9},
    {"name": "AI-assisted coding", "weight": 1.0},
    {"name": "Behavioral and leadership", "weight": 0.9},
    {"name": "Backend", "weight": 0.7},
    {"name": "Networking", "weight": 0.6},
    {"name": "Frontend", "weight": 0.7},
    {"name": "AI in production apps", "weight": 0.6},
]

concepts = []


def c(area, name, description, resources, requires=()):
    item = {"area": area, "name": name, "description": description}
    reqs = []
    for r in requires:
        if isinstance(r, str):
            r = {"name": r}
        reqs.append(r)
    if reqs:
        item["requires"] = reqs
    item["resources"] = resources
    concepts.append(item)


def soft(name, area=None):
    r = {"name": name, "kind": "soft"}
    if area:
        r["area"] = area
    return r


def hard(name, area=None):
    r = {"name": name, "kind": "hard"}
    if area:
        r["area"] = area
    return r


# ===== Data structures and algorithms =====
A = "Data structures and algorithms"
c(A, "Big O", "Time and space complexity, common runtimes, amortized analysis.", [
    hub_dsa("Estruturas de dados", "Big O Notation", 17),
    neetcode("Arrays & Hashing", ["Contains Duplicate", "Valid Anagram"]),
])
c(A, "Arrays", "Dynamic arrays, in-place updates, prefix sums and matrix traversal.", [
    hub_dsa("Arrays", "Arrays estáticos vs dinâmicos + Cache e Arrays + Intersecção Entre Arrays + "
            "Problema complexo de subarrays", 39),
    hub_dsa("Estruturas de dados", "Arrays [Aula também disponível no Youtube]", 16),
    neetcode("Arrays & Hashing", ["Product of Array Except Self", "Valid Sudoku", "Longest Consecutive Sequence"]),
], [hard("Big O")])
c(A, "Hash maps and sets", "Hashing, collisions, load factor; counting and lookup patterns.", [
    hub_dsa("Estruturas de dados", "Hashmap", 12),
    hub_dsa("Módulo Bônus", "Implementando um HashMap", 16),
    hub_dsa("Arrays", "Mapas de Frequência + Hash / Elementos Duplicados + Problema com HashMap", 15),
    hub_top10("Hashmap (1. Two Sum)", 9),
    neetcode("Arrays & Hashing", ["Two Sum", "Group Anagrams", "Top K Frequent Elements", "Encode and Decode Strings"]),
], [hard("Arrays")])
c(A, "Strings", "String building, character counting, palindromes and parsing.", [
    hub_dsa("Strings", "Imutabilidade e Strings + Inverter Strings", 19),
    hi("ai-coding/patterns/string-matching", "String Matching & Parsing"),
], [soft("Arrays"), soft("Hash maps and sets")])
c(A, "Two pointers", "Converging and same-direction pointers over sorted arrays and strings.", [
    hi("code/two-pointers/overview", "Two Pointers"),
    hub_dsa("Arrays", "Two Pointer", 6),
    hub_top10("Two Pointer (125. Valid Palindrome)", 7),
    neetcode("Two Pointers", ["Valid Palindrome", "Two Sum II", "3Sum", "Container With Most Water", "Trapping Rain Water"]),
], [hard("Arrays")])
c(A, "Sliding window", "Fixed and variable-length windows with a hash map or counter.", [
    hi("code/sliding-window/variable-length", "Variable Length Sliding Window"),
    hub_dsa("Arrays", "Sliding Window", 8),
    hub_top10("Sliding Window (3. Longest Substring Without Repeating Characters)", 8),
    neetcode("Sliding Window", ["Best Time to Buy And Sell Stock", "Longest Substring Without Repeating Characters",
                                "Longest Repeating Character Replacement", "Permutation In String",
                                "Minimum Window Substring", "Sliding Window Maximum"]),
], [hard("Two pointers"), soft("Hash maps and sets")])
c(A, "Binary search", "Search in sorted data, rotated arrays and binary search on the answer.", [
    hub_dsa("Arrays", "Binary Search + Exponential Search", 13),
    hi("code/binary-search/overview", "Binary Search"),
    neetcode("Binary Search", ["Binary Search", "Search a 2D Matrix", "Koko Eating Bananas",
                               "Find Minimum In Rotated Sorted Array", "Search In Rotated Sorted Array",
                               "Time Based Key Value Store", "Median of Two Sorted Arrays"]),
], [hard("Arrays")])
c(A, "Linked lists", "Pointer manipulation, dummy heads, reversal and merging.", [
    hub_dsa("Linked Lists", "Implementação Linked Lists + Inverter uma linked list + "
            "Palíndromo em Linked Lists", 22),
    hub_dsa("Estruturas de dados", "Linked Lists", 6),
    hi("code/linked-list/overview", "Linked List"),
    hub_top10("Linked Lists (21. Merge Two Sorted Lists)", 9),
    neetcode("Linked List", ["Reverse Linked List", "Merge Two Sorted Lists", "Reorder List",
                             "Remove Nth Node From End of List", "Copy List With Random Pointer",
                             "Add Two Numbers", "Merge K Sorted Lists", "Reverse Nodes In K Group"]),
], [hard("Big O")])
c(A, "Fast and slow pointers", "Cycle detection and finding the middle with two speeds.", [
    hub_dsa("Linked Lists", "Encontrar o meio de uma linked list + Encontrar ciclos na linked list", 9),
    hi("code/linked-list/linked-list-cycle", "Linked List Cycle"),
    neetcode("Linked List", ["Linked List Cycle", "Find The Duplicate Number"]),
], [hard("Linked lists"), soft("Two pointers")])
c(A, "Stack", "LIFO processing, matching brackets, expression evaluation, min stack.", [
    hub_dsa("Stack", "Primeira implementação de stack + Implementando stack com linked list + "
            "Implementando min stack + Resolvendo exercício de parênteses balanceados", 27),
    hi("code/stack/overview", "Stack"),
    hub_top10("Stack (155. Min stack)", 7),
    neetcode("Stack", ["Valid Parentheses", "Min Stack", "Evaluate Reverse Polish Notation", "Generate Parentheses"]),
], [hard("Arrays")])
c(A, "Monotonic stack", "Next greater/smaller element and histogram problems.", [
    hub_dsa("Stack", "Resolvendo exercício de Stack (739. Daily Temperatures) + Monotonic Stack", 21),
    hi("code/stack/monotonic-stack", "Monotonic Stack"),
    neetcode("Stack", ["Daily Temperatures", "Car Fleet", "Largest Rectangle In Histogram"]),
], [hard("Stack")])
c(A, "Queues and deques", "FIFO queues, circular buffers and monotonic deques.", [
    hub_dsa("Estruturas de dados", "Queues | Filas", 5),
    hub_dsa("LeetCode", "Fila Circular", 13),
    neetcode("Sliding Window", ["Sliding Window Maximum"]),
], [hard("Arrays")])
c(A, "Sorting", "Merge sort, quicksort, heap sort, stability and quickselect.", [
    hub_dsa("Sorting", "BubbleSort + QuickSort + MergeSort", 41),
    neetcode("Heap / Priority Queue", ["Kth Largest Element In An Array"]),
], [hard("Big O")])
c(A, "Binary trees", "Tree DFS with recursion: return values, passing state down, path problems.", [
    hub_dsa("Binary Trees", "Implementação Binary Tree + Binary Tree Traversals + DFS + LeetCode com DFS", 29),
    hub_dsa("Estruturas de dados", "Binary Trees | Árvores Binárias", 2),
    hi("code/depth-first-search/introduction", "Depth-First Search"),
    hub_top10("Árvores Binárias (104. Maximum Depth of Binary Tree)", 8),
    neetcode("Trees", ["Invert Binary Tree", "Maximum Depth of Binary Tree", "Diameter of Binary Tree",
                       "Balanced Binary Tree", "Same Tree", "Subtree of Another Tree",
                       "Count Good Nodes In Binary Tree", "Binary Tree Maximum Path Sum",
                       "Construct Binary Tree From Preorder And Inorder Traversal",
                       "Serialize And Deserialize Binary Tree"]),
], [hard("Linked lists")])
c(A, "Binary search trees", "BST invariants, validation, in-order traversal and LCA.", [
    hi("code/depth-first-search/validate-binary-search-tree", "Validate Binary Search Tree"),
    neetcode("Trees", ["Lowest Common Ancestor of a Binary Search Tree", "Validate Binary Search Tree",
                       "Kth Smallest Element In a Bst"]),
], [hard("Binary trees")])
c(A, "Tree BFS", "Level-order traversal with a queue.", [
    hub_dsa("Binary Trees", "BFS + LeetCode com BFS", 13),
    hi("code/breadth-first-search/fundamentals", "Breadth-First Search"),
    neetcode("Trees", ["Binary Tree Level Order Traversal", "Binary Tree Right Side View"]),
], [hard("Binary trees"), soft("Queues and deques")])
c(A, "Heap", "Binary heaps and priority queues: top-k, two heaps, k-way merge.", [
    hub_dsa("Heap", "Heap parte 1 + Heap parte 2 + Implementação de Heap + Exercício 1 de Heap + "
            "Exercício 2 de Heap", 41),
    hi("code/heap/overview", "Heap"),
    neetcode("Heap / Priority Queue", ["Kth Largest Element In a Stream", "Last Stone Weight",
                                       "K Closest Points to Origin", "Task Scheduler", "Design Twitter",
                                       "Find Median From Data Stream"]),
], [hard("Binary trees")])
c(A, "Intervals", "Sorting by start, merging and sweeping intervals.", [
    hi("code/intervals/overview", "Intervals"),
    neetcode("Intervals", ["Insert Interval", "Merge Intervals", "Non Overlapping Intervals", "Meeting Rooms",
                           "Meeting Rooms II", "Minimum Interval to Include Each Query"]),
], [hard("Sorting")])
c(A, "Tries", "Prefix trees for word search and autocomplete.", [
    hub_dsa("Estruturas de dados", "Trie", 4),
    neetcode("Tries", ["Implement Trie Prefix Tree", "Design Add And Search Words Data Structure", "Word Search II"]),
], [hard("Binary trees"), soft("Strings")])
c(A, "Graphs", "Adjacency lists, DFS on graphs and grids, connected components.", [
    hub_dsa("Grafos", "Clonar um Grafo + Grafo Direcionado", 15),
    hub_dsa("Estruturas de dados", "Grafos", 1),
    hi("code/depth-first-search/graphs-overview", "Graphs Overview"),
    hub_top10("Grafos (200. Number of Islands)", 13),
    neetcode("Graphs", ["Number of Islands", "Clone Graph", "Max Area of Island", "Pacific Atlantic Water Flow",
                        "Surrounded Regions"]),
], [hard("Binary trees"), soft("Hash maps and sets")])
c(A, "Graph BFS", "Shortest paths in unweighted graphs and multi-source BFS.", [
    hi("code/breadth-first-search/graphs-overview", "BFS on Graphs"),
    neetcode("Graphs", ["Rotting Oranges", "Walls And Gates", "Word Ladder"]),
], [hard("Graphs"), soft("Tree BFS")])
c(A, "Topological sort", "Ordering a DAG with Kahn's algorithm or DFS; cycle detection.", [
    hub_dsa("Grafos", "Exercício de Grafo no LeetCode (207. Course Schedule)", 9),
    hi("ai-coding/patterns/topological-sort", "Topological Sort"),
    neetcode("Graphs", ["Course Schedule", "Course Schedule II", "Alien Dictionary"]),
], [hard("Graphs")])
c(A, "Union-find", "Disjoint sets with path compression and union by rank.", [
    neetcode("Graphs", ["Redundant Connection", "Number of Connected Components In An Undirected Graph",
                        "Graph Valid Tree"]),
], [hard("Graphs")])
c(A, "Weighted shortest paths", "Dijkstra, Bellman-Ford and when to use each.", [
    hub_dsa("Grafos", "Algoritmo de Dijkstra (Explicação) + Implementação do algoritmo de Dijkstra + "
            "Exercício de Dijkstra no LeetCode", 31),
    hi("ai-coding/patterns/graph-search", "Graph Search & Pathfinding"),
    neetcode("Advanced Graphs", ["Network Delay Time", "Swim In Rising Water", "Cheapest Flights Within K Stops",
                                 "Reconstruct Itinerary"]),
], [hard("Graph BFS"), hard("Heap")])
c(A, "Minimum spanning tree", "Prim's and Kruskal's algorithms.", [
    neetcode("Advanced Graphs", ["Min Cost to Connect All Points"]),
], [hard("Union-find"), soft("Heap")])
c(A, "Backtracking", "Exploring the solution space: subsets, permutations, combinations, pruning.", [
    hi("code/backtracking/overview", "Backtracking"),
    hub_top10("Backtracking (17. Letter Combinations of a Phone Number)", 8),
    neetcode("Backtracking", ["Subsets", "Combination Sum", "Permutations", "Subsets II", "Combination Sum II",
                              "Word Search", "Palindrome Partitioning", "Letter Combinations of a Phone Number",
                              "N Queens"]),
], [hard("Binary trees")])
c(A, "Greedy algorithms", "Local choices with an exchange argument; jump game and scheduling.", [
    hi("ai-coding/patterns/greedy-algorithms", "Greedy & Bin Packing"),
    neetcode("Greedy", ["Maximum Subarray", "Jump Game", "Jump Game II", "Gas Station", "Hand of Straights",
                        "Merge Triplets to Form Target Triplet", "Partition Labels", "Valid Parenthesis String"]),
], [soft("Sorting")])
c(A, "1-D dynamic programming", "Memoization vs tabulation; linear recurrences.", [
    hub_dsa("LeetCode", "Dynamic Programming 1", 8),
    hi("ai-coding/patterns/dynamic-programming", "Dynamic Programming"),
    hub_top10("Dynamic Programming (198. House robber)", 12),
    neetcode("1-D Dynamic Programming", ["Climbing Stairs", "Min Cost Climbing Stairs", "House Robber",
                                         "House Robber II", "Longest Palindromic Substring", "Palindromic Substrings",
                                         "Decode Ways", "Coin Change", "Maximum Product Subarray", "Word Break",
                                         "Longest Increasing Subsequence", "Partition Equal Subset Sum"]),
], [soft("Backtracking")])
c(A, "2-D dynamic programming", "Grid DP, knapsack, LCS and edit distance.", [
    hub_dsa("LeetCode", "Dynamic Programming 2 + Knapsack", 28),
    neetcode("2-D Dynamic Programming", ["Unique Paths", "Longest Common Subsequence",
                                         "Best Time to Buy And Sell Stock With Cooldown", "Coin Change II",
                                         "Target Sum", "Interleaving String", "Longest Increasing Path In a Matrix",
                                         "Distinct Subsequences", "Edit Distance", "Burst Balloons",
                                         "Regular Expression Matching"]),
], [hard("1-D dynamic programming")])
c(A, "Bit manipulation", "Masks, XOR tricks, counting bits.", [
    hub_dsa("Binários", "Introdução + Left e right shift + AND, OR, NOT, XOR + "
            "Problema de LeetCode com XOR + Problema de LeetCode com >> e &", 17),
    hub_top10("Operações com Binários (191. Number of 1 bits)", 6),
    neetcode("Bit Manipulation", ["Single Number", "Number of 1 Bits", "Counting Bits", "Reverse Bits",
                                  "Missing Number", "Sum of Two Integers", "Reverse Integer"]),
], [soft("Big O")])
c(A, "Math and matrix problems", "Matrix rotation, spiral order, fast exponentiation.", [
    neetcode("Math & Geometry", ["Rotate Image", "Spiral Matrix", "Set Matrix Zeroes", "Happy Number", "Plus One",
                                 "Pow(x, n)", "Multiply Strings", "Detect Squares"]),
], [soft("Arrays")])
c(A, "Data structure design", "Composing structures for an API: LRU cache, time-based store.", [
    hub_dsa("LeetCode", "LRU Cache", 19),
    hi("ai-coding/patterns/data-structure-design", "Data Structure Design"),
    neetcode("Linked List", ["LRU Cache"]),
], [hard("Hash maps and sets"), hard("Linked lists")])
c(A, "Bloom filters", "Probabilistic membership with false positives; sizing and hash count.", [
    hub_dsa("Módulo Bônus", "Bloom Filter", 12),
    hi("system-design/deep-dives/data-structures-for-big-data", "Data Structures for Big Data"),
], [hard("Hash maps and sets")])
c(A, "Coding interview approach", "Clarify, find the pattern, talk through trade-offs, test by hand.", [
    hub_dsa("Preparo Para Entrevistas", "O que os entrevistadores buscam + "
            "Lidando com Multiplas Resoluções em uma Entrevista + Preparo Para Entrevista e Modelos", 17),
    web("Beyond Cracking the Coding Interview (free chapters)",
        "https://interviewing.io/blog/nine-free-chapters-of-beyond-cracking-the-coding-interview"),
    web("Tech Interview Handbook: Coding interview techniques",
        "https://www.techinterviewhandbook.org/coding-interview-techniques/"),
    web("Grind 75", "https://www.techinterviewhandbook.org/grind75", kind="practice"),
], [soft("Big O")])

# ===== Distributed systems =====
D = "Distributed systems"
c(D, "Partitioning", "Splitting data across nodes: key-range vs hash, rebalancing, hot spots.", [
    ddia("ch. 6"),
    hi("system-design/core-concepts/sharding", "Sharding"),
    hub_sd("Bancos de Dados (SQL)", "Sharding + Particoes logicas", 27),
])
c(D, "Replication", "Keeping copies of the same data on several nodes.", [
    ddia("ch. 5"),
    kleppmann("Lecture 5: Replication"),
], [soft("Partitioning")])
c(D, "Leaderless replication and quorums", "Dynamo-style replication, read/write quorums, read repair.", [
    ddia("ch. 5, Leaderless Replication"),
    hi("system-design/deep-dives/cassandra", "Cassandra"),
], [hard("Replication")])
c(D, "CAP theorem", "Consistency vs availability under partitions; PACELC.", [
    hi("system-design/core-concepts/cap-theorem", "CAP Theorem"),
    hub_sd("Bancos de Dados (SQL)", "teorema de CAP", 10),
], [soft("Replication")])
c(D, "Transactions and isolation levels", "ACID vs BASE, anomalies, read committed, snapshot isolation, serializable.", [
    ddia("ch. 7"),
    hub_sd("Bancos de Dados (SQL)", "ACID + BASE", 12),
    web("PostgreSQL docs: Transaction Isolation", "https://www.postgresql.org/docs/current/transaction-iso.html"),
])
c(D, "Faults, clocks and partial failure", "Unreliable networks, clock skew, process pauses, fencing tokens.", [
    ddia("ch. 8"),
    kleppmann("Lectures 2-3: Models of distributed systems; Time"),
], [soft("Replication")])
c(D, "Consistency models", "Linearizability, causal and eventual consistency.", [
    ddia("ch. 9, Consistency Guarantees + Linearizability"),
    kleppmann("Lecture 7: Replica consistency"),
    web("Jepsen: Consistency Models", "https://jepsen.io/consistency"),
], [hard("Replication")])
c(D, "Consensus", "Raft, leader election and coordination services like ZooKeeper.", [
    ddia("ch. 9, Distributed Transactions and Consensus"),
    kleppmann("Lecture 6: Consensus"),
    web("The Raft Consensus Algorithm", "https://raft.github.io/"),
    hi("system-design/deep-dives/zookeeper", "ZooKeeper"),
], [hard("Consistency models"), soft("Faults, clocks and partial failure")])
c(D, "Distributed transactions", "Two-phase commit, its failure modes and the alternatives.", [
    ddia("ch. 9, Atomic Commit and Two-Phase Commit"),
], [hard("Transactions and isolation levels"), soft("Consensus")])
c(D, "Encoding and schema evolution", "JSON, Protobuf, Avro; forward and backward compatibility.", [
    ddia("ch. 4"),
])
c(D, "Storage engines", "LSM-trees vs B-trees, write amplification, OLTP vs OLAP storage.", [
    ddia("ch. 3"),
])
c(D, "Idempotency and exactly-once", "Idempotency keys, deduplication and effectively-once processing.", [
    web("Stripe: Designing robust and predictable APIs with idempotency", "https://stripe.com/blog/idempotency"),
    ddia("ch. 11, Fault Tolerance"),
], [soft("Faults, clocks and partial failure")])
c(D, "Batch processing", "MapReduce, dataflow engines and joins at scale.", [
    ddia("ch. 10"),
], [soft("Partitioning")])
c(D, "Stream processing", "Logs, event streams, windowing and stream joins.", [
    ddia("ch. 11"),
    hi("system-design/deep-dives/flink", "Flink"),
], [soft("Batch processing"), soft("Kafka and event logs", "System design")])

# ===== System design =====
S = "System design"
c(S, "System design delivery framework", "Requirements, core entities, API, high-level design, deep dives.", [
    hi("system-design/in-a-hurry/delivery", "Delivery Framework"),
    hub_sd("Preparação Para Entrevistas", "Framework de Design + Técnicas de System Design", 24),
    xu1("ch. 3"),
])
c(S, "Requirements and estimation", "Functional vs non-functional requirements, SLAs, Little's law, numbers to know.", [
    hi("system-design/core-concepts/numbers-to-know", "Numbers to Know"),
    hub_sd("Requisitos e Estimativas", "requirements + SLA + littles law + estimativas back of envelope", 39),
    xu1("ch. 2"),
], [soft("System design delivery framework")])
c(S, "Scaling from zero to millions", "Vertical vs horizontal scaling, stateless tiers, the classic scaling path.", [
    xu1("ch. 1"),
    hub_sd("Intro", "O que é System Design? + Client Server", 23),
    hub_sd("Preparação Para Entrevistas", "Escalando pra Milhões", 13),
])
c(S, "API design", "REST resources, pagination, versioning, RPC vs REST vs GraphQL.", [
    hi("system-design/core-concepts/api-design", "API Design"),
    hub_sd("Networking", "protocolo e APIS + Rest e Restful", 22),
], [soft("HTTP fundamentals", "Networking")])
c(S, "Data modeling", "Entities, access patterns, normalization vs denormalization.", [
    hi("system-design/core-concepts/data-modeling", "Data Modeling"),
    ddia("ch. 2"),
])
c(S, "Choosing a database", "Relational vs document, key-value, wide-column and graph stores.", [
    hub_sd("Bancos de Dados (SQL)", "Introdução a Bancos de Dados + DBs", 30),
    hub_sd("NoSQL", "NoSQL Intro", 13),
    hi("system-design/deep-dives/postgres", "PostgreSQL"),
], [hard("Data modeling"), soft("CAP theorem", "Distributed systems")])
c(S, "Caching", "Cache-aside, write-through, write-behind, eviction, invalidation and stampedes.", [
    hi("system-design/core-concepts/caching", "Caching"),
    hub_sd("Cache", "Cache + Estimativas com Cache + Tópicos adicionais sobre Cache", 25),
], [soft("Scaling from zero to millions")])
c(S, "Redis", "Data structures, persistence, clustering and common uses (cache, locks, rate limits, leaderboards).", [
    hi("system-design/deep-dives/redis", "Redis"),
], [hard("Caching")])
c(S, "Consistent hashing", "Hash rings, virtual nodes and minimal rebalancing.", [
    hi("system-design/core-concepts/consistent-hashing", "Consistent Hashing"),
    xu1("ch. 5"),
], [hard("Partitioning", "Distributed systems")])
c(S, "Load balancers", "L4 vs L7, algorithms, health checks, reverse proxies.", [
    hub_sd("Load Balancers", "load balancer + Load Balancer - Aula avançada", 26),
    web("System Design Primer: Load balancer", "https://github.com/donnemartin/system-design-primer#load-balancer"),
], [soft("Scaling from zero to millions")])
c(S, "API gateway", "Routing, auth offloading and aggregation at the edge.", [
    hub_sd("API Gateway", "API gateway", 6),
    hi("system-design/deep-dives/api-gateway", "API Gateway"),
], [soft("Load balancers")])
c(S, "Rate limiting", "Token bucket, leaky bucket, sliding window; distributed counters.", [
    hub_sd("API Gateway", "rate limit", 13),
    xu1("ch. 4"),
    hi("system-design/problem-breakdowns/distributed-rate-limiter", "Rate Limiter", kind="practice"),
], [soft("API gateway"), soft("Redis")])
c(S, "CDN", "Push vs pull CDNs, edge caching and cache keys.", [
    hub_sd("CDN", "CDN-1 + Mais sobre CDN", 16),
    web("System Design Primer: Content delivery network",
        "https://github.com/donnemartin/system-design-primer#content-delivery-network"),
], [hard("Caching")])
c(S, "Message queues", "Delivery guarantees, consumers, partitioning, scaling limits and dead-letter queues.", [
    hub_sd("Queues (Filas)", "message queue + Filas e DBs + Tipos de Entregas de Mensagens + "
           "Particionamento + Consumidores + Escalando Filas + Limites de Escala + Dead Letter Queue", 53),
    az("competing-consumers", "Competing Consumers"),
    xu2("ch. 4"),
])
c(S, "Kafka and event logs", "Partitioned logs, consumer groups, offsets and retention.", [
    hi("system-design/deep-dives/kafka", "Kafka"),
], [hard("Message queues"), soft("Partitioning", "Distributed systems")])
c(S, "Event-driven architecture", "Pub/sub, choreography vs orchestration, eventual consistency between services.", [
    hub_sd("Conceitos Adicionais e Padrões de Arquitetura", "Event Driven", 6),
    az("publisher-subscriber", "Publisher-Subscriber"),
], [soft("Message queues")])
c(S, "Real-time updates", "Polling, long polling, SSE, WebSockets and pub/sub fan-out.", [
    hi("system-design/patterns/realtime-updates", "Real-time Updates"),
    hub_sd("Networking", "Protocolos Real Time + Gerenciar Estado na Web", 16),
], [soft("TCP and UDP", "Networking")])
c(S, "Dealing with contention", "Optimistic vs pessimistic locking, reservations and distributed locks.", [
    hi("system-design/patterns/dealing-with-contention", "Dealing with Contention"),
    hub_sd("Bancos de Dados (SQL)", "Locks Otimistas e Pessimistas + Locks", 15),
], [soft("Transactions and isolation levels", "Distributed systems")])
c(S, "Multi-step processes and sagas", "Sagas, compensation, workflow engines like Temporal.", [
    hi("system-design/patterns/multi-step-processes", "Multi-step Processes"),
    hub_sd("Conceitos Adicionais e Padrões de Arquitetura", "SAGA", 10),
    az("saga", "Saga"),
], [soft("Event-driven architecture"), soft("Distributed transactions", "Distributed systems")])
c(S, "Scaling reads", "Read replicas, caching layers and denormalized views.", [
    hi("system-design/patterns/scaling-reads", "Scaling Reads"),
    hub_sd("Bancos de Dados (SQL)", "Reads, Writes e Gargalos + Otimizações de Bancos de Dados + Federations", 41),
], [soft("Caching"), soft("Replication", "Distributed systems")])
c(S, "Scaling writes", "Sharding, batching, write queues and hot-key mitigation.", [
    hi("system-design/patterns/scaling-writes", "Scaling Writes"),
], [hard("Partitioning", "Distributed systems")])
c(S, "Handling large blobs", "Object storage, presigned URLs, multipart and chunked uploads.", [
    hi("system-design/patterns/large-blobs", "Handling Large Blobs"),
    hub_sd("Blob Store", "Blob Store Parte 1-3", 18),
    xu2("ch. 9"),
])
c(S, "Long-running tasks", "Async job queues, workers, progress and retries.", [
    hi("system-design/patterns/long-running-tasks", "Managing Long Running Tasks"),
], [soft("Message queues")])
c(S, "Unique ID generation", "Auto-increment, UUIDs, Snowflake IDs and ticket servers.", [
    hub_sd("Sequencer", "Sequencer", 17),
    xu1("ch. 7"),
])
c(S, "Search and inverted indexes", "Inverted indexes, ranking basics and Elasticsearch.", [
    hi("system-design/deep-dives/elasticsearch", "Elasticsearch"),
    hub_sd("Conceitos Adicionais e Padrões de Arquitetura", "Elastic Search", 8),
], [soft("Storage engines", "Distributed systems")])
c(S, "Geospatial indexing", "Geohash, quadtrees and proximity search.", [
    hi("system-design/deep-dives/proximity-search", "Proximity Search"),
    xu2("ch. 1"),
])
c(S, "Change data capture", "Streaming database changes to caches, search and other services.", [
    hi("system-design/deep-dives/change-data-capture", "Change Data Capture"),
], [soft("Kafka and event logs")])
c(S, "Wide-column and key-value stores", "Cassandra and DynamoDB data modeling around partition keys.", [
    hi("system-design/deep-dives/dynamodb", "DynamoDB"),
], [hard("Choosing a database"), soft("Leaderless replication and quorums", "Distributed systems")])
c(S, "CQRS and event sourcing", "Separate read/write models; the event log as the source of truth.", [
    hub_sd("Conceitos Adicionais e Padrões de Arquitetura", "Event Sourcing + CQRS", 22),
    az("cqrs", "CQRS"),
], [soft("Event-driven architecture")])
c(S, "Microservices vs monolith", "When to split, service boundaries, the modular monolith.", [
    hub_sd("Microsserviços e Monolitos", "Microsserviços e Monolitos - Parte 1-3", 23),
    hub_sd("Conceitos Adicionais e Padrões de Arquitetura", "Arquitetura Multi-Tier", 6),
])
c(S, "Gateways, BFF and service mesh", "Backends for frontends, sidecars and service meshes.", [
    hub_sd("Conceitos Adicionais e Padrões de Arquitetura", "BFF + Service Mesh", 12),
    az("backends-for-frontends", "Backends for Frontends"),
], [soft("API gateway"), soft("Microservices vs monolith")])
c(S, "Resilience patterns", "Timeouts, retries with backoff and jitter, circuit breakers, bulkheads, load shedding.", [
    hub_sd("Preparação Para Entrevistas", "Padrões de Resiliência", 9),
    az("circuit-breaker", "Circuit Breaker"),
    web("Google SRE book: Addressing Cascading Failures",
        "https://sre.google/sre-book/addressing-cascading-failures/"),
], [soft("Microservices vs monolith")])
c(S, "Migration patterns", "Strangler fig and anti-corruption layers for incremental rewrites.", [
    az("strangler-fig", "Strangler Fig"),
], [soft("Microservices vs monolith")])
c(S, "Deployment strategies", "Rolling, blue-green and canary deploys; feature flags.", [
    hub_sd("Deploys e Escalabilidade", "Deploys + Deploys - Parte 2", 20),
])
c(S, "Design anti-patterns", "Chatty I/O, busy database, retry storms and other common mistakes.", [
    hub_sd("Conceitos Adicionais e Padrões de Arquitetura", "design anti-patterns + design alto nivel", 24),
    web("Azure: Performance antipatterns for cloud applications",
        "https://learn.microsoft.com/en-us/azure/architecture/antipatterns/"),
])

# Practice problems: attempt on paper (45 min), then compare with the breakdown.
PROBLEMS = [
    ("Design a URL shortener", "bitly", "Bitly", xu1("ch. 8"),
     ["Unique ID generation", "Caching"]),
    ("Design a file storage service", "dropbox", "Dropbox", xu1("ch. 15"),
     ["Handling large blobs"]),
    ("Design a ticket booking system", "ticketmaster", "Ticketmaster", xu2("ch. 7"),
     ["Dealing with contention"]),
    ("Design a news feed", "fb-news-feed", "FB News Feed", xu1("ch. 11"),
     ["Scaling reads", "Caching"]),
    ("Design a chat system", "whatsapp", "WhatsApp", xu1("ch. 12"),
     ["Real-time updates"]),
    ("Design a video platform", "youtube", "YouTube", xu1("ch. 14"),
     ["Handling large blobs", "CDN"]),
    ("Design a ride-sharing service", "uber", "Uber", xu2("ch. 2"),
     ["Geospatial indexing", "Real-time updates"]),
    ("Design a web crawler", "web-crawler", "Web Crawler", xu1("ch. 9"),
     ["Message queues"]),
    ("Design an ad click aggregator", "ad-click-aggregator", "Ad Click Aggregator", xu2("ch. 6"),
     ["Kafka and event logs"]),
    ("Design a top-k system", "top-k", "YouTube Top K", xu2("ch. 10"),
     ["Kafka and event logs", "Redis"]),
    ("Design a notification system", "notification-system", "Notification System", xu1("ch. 10"),
     ["Message queues"]),
    ("Design a payment system", "payment-system", "Payment System", xu2("ch. 11"),
     ["Multi-step processes and sagas"]),
    ("Design a metrics monitoring system", "metrics-monitoring", "Metrics Monitoring", xu2("ch. 5"),
     ["Kafka and event logs"]),
    ("Design a distributed cache", "distributed-cache", "Distributed Cache", xu1("ch. 6"),
     ["Consistent hashing"]),
    ("Design a job scheduler", "job-scheduler", "Job Scheduler", None,
     ["Long-running tasks"]),
    ("Design a collaborative editor", "google-docs", "Google Docs", None,
     ["Real-time updates"]),
    ("Design a flash sale", "flash-sale", "Flash Sale", None,
     ["Dealing with contention", "Rate limiting"]),
    ("Design an LLM chat app", "chatgpt", "ChatGPT", None,
     ["Real-time updates"]),
]
for name, slug, title, chapter, reqs in PROBLEMS:
    res = [hi(f"system-design/problem-breakdowns/{slug}", title, kind="practice")]
    if chapter:
        res.append(chapter)
    if slug == "whatsapp":
        res.append(hub_sd("Entrevistas na Prática", "Whatsapp: Aula 1-4", 63))
    c(S, name, f"Practice problem: design {title} in 45 minutes, then compare with the breakdown.", res,
      [hard("System design delivery framework")] + [soft(r) for r in reqs])
c(S, "System design mock interviews", "Full mock interviews; do at least 2-3 before a real loop.", [
    hub_sd("Bônus: Mock Interviews", "Mock Interview 1-2", 122),
    hub_sd("Entrevistas na Prática", "Google: Aula 1-3", 41),
    web("interviewing.io mock interviews", "https://interviewing.io/", kind="practice"),
], [hard("System design delivery framework"), soft("Design a URL shortener"), soft("Design a chat system")])

# ===== Networking =====
N = "Networking"
c(N, "How the internet works", "Packets, IP addressing, routing, clients and servers.", [
    hub_sd("Networking", "Introdução de Network + Servers", 14),
    hi("system-design/core-concepts/networking-essentials", "Networking Essentials"),
])
c(N, "DNS", "Resolution, record types, TTLs and DNS-based routing.", [
    hub_sd("DNS", "DNS + Endereço de IP + DNS Routing", 32),
    web("Cloudflare: What is DNS?", "https://www.cloudflare.com/learning/dns/what-is-dns/"),
], [soft("How the internet works")])
c(N, "TCP and UDP", "Handshakes, reliability, congestion control; when UDP wins.", [
    hub_sd("Networking", "TCP, UDP e RPC", 9),
    hi("system-design/core-concepts/networking-essentials", "Networking Essentials"),
], [hard("How the internet works")])
c(N, "TLS and HTTPS", "Certificates, the TLS handshake and what HTTPS protects.", [
    web("Cloudflare: What happens in a TLS handshake?",
        "https://www.cloudflare.com/learning/ssl/what-happens-in-a-tls-handshake/"),
], [hard("TCP and UDP")])
c(N, "HTTP fundamentals", "Methods, status codes, headers, caching headers and cookies.", [
    hub_sd("Networking", "HTTP", 6),
    web("MDN: Overview of HTTP", "https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Overview"),
], [hard("TCP and UDP")])
c(N, "HTTP/2 and HTTP/3", "Multiplexing, head-of-line blocking and QUIC.", [
    web("Cloudflare: What is HTTP/3?", "https://www.cloudflare.com/learning/performance/what-is-http3/"),
], [hard("HTTP fundamentals"), soft("TLS and HTTPS")])

# ===== Backend =====
B = "Backend"
c(B, "Database indexing", "B-tree indexes, composite and covering indexes, when indexes hurt.", [
    web("Use The Index, Luke", "https://use-the-index-luke.com/"),
    hi("system-design/core-concepts/db-indexing", "Database Indexing"),
], [soft("Storage engines", "Distributed systems")])
c(B, "Query plans with EXPLAIN", "Reading Postgres plans, scans vs index scans, N+1 queries.", [
    web("PostgreSQL docs: Using EXPLAIN", "https://www.postgresql.org/docs/current/using-explain.html"),
], [hard("Database indexing")])
c(B, "MVCC and locking in Postgres", "Row versions, vacuum, row and advisory locks.", [
    web("PostgreSQL docs: Concurrency Control", "https://www.postgresql.org/docs/current/mvcc.html"),
], [hard("Transactions and isolation levels", "Distributed systems")])
c(B, "Zero-downtime migrations", "Expand/contract, backfills and locks taken by schema changes.", [
    web("strong_migrations: dangerous operations", "https://github.com/ankane/strong_migrations"),
], [soft("MVCC and locking in Postgres")])
c(B, "Connection pooling", "Pool sizing, PgBouncer modes and pgx pools.", [
    web("PgBouncer: Features", "https://www.pgbouncer.org/features.html"),
])
c(B, "Authentication: sessions and tokens", "Cookie sessions vs JWTs, expiry, refresh and revocation.", [
    hub_sd("Auth", "Autenticação e Autorização + Proteção de Dados", 21),
    web("OWASP: Session Management Cheat Sheet",
        "https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html"),
], [soft("HTTP fundamentals", "Networking")])
c(B, "OAuth 2.0 and OpenID Connect", "Authorization code + PKCE, scopes, ID tokens, identity providers.", [
    hub_sd("Auth", "Keycloak, Cognito e Auth0", 5),
    web("OAuth 2.0", "https://oauth.net/2/"),
], [hard("Authentication: sessions and tokens")])
c(B, "Password storage", "Salting and slow hashes: bcrypt, scrypt, Argon2.", [
    web("OWASP: Password Storage Cheat Sheet",
        "https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html"),
])
c(B, "Web security essentials", "OWASP Top 10, CORS, CSRF, CSP and WAFs.", [
    web("OWASP Top 10", "https://owasp.org/Top10/"),
    hub_sd("Networking", "Redes e Infrasec + WAF", 21),
], [soft("HTTP fundamentals", "Networking")])
c(B, "gRPC and Protocol Buffers", "IDL, streaming RPCs, deadlines; gRPC vs REST.", [
    web("gRPC: Introduction", "https://grpc.io/docs/what-is-grpc/introduction/"),
], [soft("API design", "System design"), soft("Encoding and schema evolution", "Distributed systems")])
c(B, "Go concurrency", "Goroutines, channels, select, sync primitives and pipelines.", [
    web("Go blog: Pipelines and cancellation", "https://go.dev/blog/pipelines"),
    book("Concurrency in Go (Katherine Cox-Buday)", "ch. 3-4"),
])
c(B, "Go context and cancellation", "Deadlines, cancellation trees and request-scoped values.", [
    web("Go blog: Context", "https://go.dev/blog/context"),
], [hard("Go concurrency")])
c(B, "Testing strategy", "The test pyramid; unit, integration and end-to-end trade-offs.", [
    web("The Practical Test Pyramid", "https://martinfowler.com/articles/practical-test-pyramid.html"),
])
c(B, "Observability", "Logs, metrics and traces; SLOs and alerting on symptoms.", [
    web("OpenTelemetry: Observability primer", "https://opentelemetry.io/docs/concepts/observability-primer/"),
    web("Google SRE book: Monitoring Distributed Systems",
        "https://sre.google/sre-book/monitoring-distributed-systems/"),
])
c(B, "Twelve-factor apps", "Config, stateless processes, disposability and dev/prod parity.", [
    web("The Twelve-Factor App", "https://12factor.net/"),
])

# ===== Frontend =====
F = "Frontend"
c(F, "How browsers render pages", "Parsing, style, layout, paint and compositing; what triggers reflow.", [
    web("Inside look at modern web browser", "https://developer.chrome.com/blog/inside-browser-part3",
        segment="part 3: inner workings of a renderer process"),
], [soft("HTTP fundamentals", "Networking")])
c(F, "JavaScript event loop", "Call stack, task and microtask queues, rendering steps.", [
    web("MDN: JavaScript execution model",
        "https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Execution_model"),
    {"title": "Jake Archibald: In The Loop", "kind": "video", "url": "https://www.youtube.com/watch?v=cCOL7MC4Pl0"},
])
c(F, "Closures and scope", "Lexical scope, closures, this binding and prototypes.", [
    web("MDN: Closures", "https://developer.mozilla.org/en-US/docs/Web/JavaScript/Guide/Closures"),
    gfe("questions/javascript", "JavaScript coding questions"),
])
c(F, "Promises and async/await", "Promise chaining, error handling, concurrency helpers.", [
    web("MDN: Using promises", "https://developer.mozilla.org/en-US/docs/Web/JavaScript/Guide/Using_promises"),
], [hard("JavaScript event loop")])
c(F, "TypeScript type system", "Narrowing, generics, unions and utility types.", [
    web("TypeScript Handbook: Narrowing", "https://www.typescriptlang.org/docs/handbook/2/narrowing.html"),
])
c(F, "CSS layout", "Flexbox and grid mental models.", [
    web("Josh Comeau: An Interactive Guide to Flexbox",
        "https://www.joshwcomeau.com/css/interactive-guide-to-flexbox/"),
])
c(F, "Core Web Vitals", "LCP, INP and CLS: what they measure and how to improve them.", [
    web("web.dev: Web Vitals", "https://web.dev/articles/vitals"),
], [soft("How browsers render pages")])
c(F, "Accessibility", "Semantic HTML, ARIA, focus management and keyboard support.", [
    web("web.dev: Learn Accessibility", "https://web.dev/learn/accessibility"),
])
c(F, "HTTP caching and service workers", "Cache-Control, revalidation and offline-first PWAs.", [
    web("web.dev: Prevent unnecessary network requests with the HTTP Cache",
        "https://web.dev/articles/http-cache"),
], [soft("HTTP fundamentals", "Networking")])
c(F, "React rendering model", "Render and commit, reconciliation, keys and preserving state.", [
    web("react.dev: Render and Commit", "https://react.dev/learn/render-and-commit"),
])
c(F, "React state", "useState, useReducer, lifting state and choosing state structure.", [
    web("react.dev: Managing State", "https://react.dev/learn/managing-state"),
], [hard("React rendering model")])
c(F, "Effects", "Synchronizing with external systems, and when you don't need an effect.", [
    web("react.dev: You Might Not Need an Effect", "https://react.dev/learn/you-might-not-need-an-effect"),
], [hard("React state")])
c(F, "Memoization in React", "useMemo, useCallback, memo and the React Compiler.", [
    web("react.dev: useMemo", "https://react.dev/reference/react/useMemo"),
], [hard("React rendering model")])
c(F, "Custom hooks", "Extracting reusable stateful logic.", [
    web("react.dev: Reusing Logic with Custom Hooks", "https://react.dev/learn/reusing-logic-with-custom-hooks"),
], [hard("Effects")])
c(F, "Context and state management", "Context + reducer, prop drilling, when to reach for a store.", [
    web("react.dev: Scaling Up with Reducer and Context",
        "https://react.dev/learn/scaling-up-with-reducer-and-context"),
], [hard("React state")])
c(F, "Server state with TanStack Query", "Query keys, staleness, invalidation and mutations.", [
    web("TkDodo: Practical React Query", "https://tkdodo.eu/blog/practical-react-query"),
], [soft("Effects")])
c(F, "Suspense and error boundaries", "Loading and error states as part of the tree.", [
    web("react.dev: Suspense", "https://react.dev/reference/react/Suspense"),
], [hard("React rendering model")])
c(F, "Server components and SSR", "Server rendering, hydration, streaming and React Server Components.", [
    web("react.dev: Server Components", "https://react.dev/reference/rsc/server-components"),
], [soft("Suspense and error boundaries")])
c(F, "Frontend testing", "Testing behavior over implementation; Testing Library and Playwright.", [
    web("Testing Library: Guiding Principles", "https://testing-library.com/docs/guiding-principles"),
], [soft("Testing strategy", "Backend")])
c(F, "Frontend system design framework", "RADIO: requirements, architecture, data model, interface, optimizations.", [
    gfe("front-end-system-design-playbook/framework", "Front End System Design Playbook", kind="reading"),
], [soft("React rendering model"), soft("Core Web Vitals")])
for name, slug, title in [
    ("Frontend design: news feed", "questions/system-design/news-feed-facebook", "News Feed"),
    ("Frontend design: autocomplete", "questions/system-design/autocomplete", "Autocomplete"),
    ("Frontend design: chat app", "questions/system-design/chat-application-messenger", "Chat App"),
    ("Frontend design: collaborative editor", "questions/system-design/collaborative-editor-google-docs",
     "Google Docs"),
]:
    c(F, name, f"Frontend system design practice: {title}.", [gfe(slug, title)],
      [hard("Frontend system design framework")])

# ===== AI-assisted coding =====
AI = "AI-assisted coding"
c(AI, "AI-enabled interview formats", "How Meta, Google and others run AI-assisted and code comprehension rounds.", [
    hi("ai-coding/overview/interview-formats", "AI Coding Interview Formats"),
    web("Exponent: Google's AI coding interview", "https://www.tryexponent.com/blog/google-ai-coding-interview"),
])
c(AI, "Codebase orientation", "Getting your bearings fast in an unfamiliar multi-file codebase.", [
    hi("ai-coding/fundamentals/codebase-orientation", "Codebase Orientation"),
    {"title": "Drill: a medium task in an unfamiliar open-source repo", "kind": "practice",
     "segment": "Pick an issue, read the code for 15 minutes before prompting, narrate, write tests"},
], [soft("AI-enabled interview formats")])
c(AI, "Planning before prompting", "Form a plan and split the work before opening the AI chat.", [
    hi("ai-coding/fundamentals/planning-your-approach", "Planning Your Approach"),
], [soft("Codebase orientation")])
c(AI, "Driving the AI", "Scoped prompts, keeping control, knowing when to write it yourself.", [
    hi("ai-coding/fundamentals/driving-the-ai", "Driving the AI"),
    web("Claude Code docs: Best practices", "https://code.claude.com/docs/en/best-practices"),
], [hard("Planning before prompting")])
c(AI, "Verifying AI output", "Reading generated code critically, tests and edge cases.", [
    hi("ai-coding/fundamentals/verification-and-testing", "Verification & Testing"),
], [hard("Driving the AI")])
c(AI, "Communicating while coding with AI", "Narrating reasoning so the interviewer sees human-led thinking.", [
    hi("ai-coding/fundamentals/communication", "Communication"),
], [soft("Driving the AI")])
for name, items in [
    ("AI-coding practice: games and simulations",
     [("battleship", "Battleship"), ("connect-four", "Connect Four"), ("card-game", "Card Game"),
      ("nonogram-solver", "Nonogram Solver")]),
    ("AI-coding practice: graphs and scheduling",
     [("route-planner", "Route Planner"), ("maze-solver", "Maze Solver"), ("task-scheduler", "Task Scheduler"),
      ("friend-recommender", "Friend Recommender")]),
    ("AI-coding practice: strings and data structures",
     [("spell-checker", "Spell Checker"), ("word-container", "Word Container"),
      ("kitchen-orders", "Kitchen Orders"), ("inventory-packer", "Inventory Packer"),
      ("maximize-unique-chars", "Maximize Unique Characters")]),
]:
    c(AI, name, "Timed practice with an AI assistant on a multi-part problem.",
      [hi(f"ai-coding/problem-breakdowns/{slug}", title, kind="practice") for slug, title in items],
      [hard("Verifying AI output")])

# ===== Behavioral and leadership =====
L = "Behavioral and leadership"
c(L, "How behavioral interviews are scored", "What interviewers look for and how level is decided.", [
    hi("behavioral/course/decode-how-behavioral-interviews-work", "Decode: How Behavioral Interviews Work"),
    web("Tech Interview Handbook: Behavioral interviews",
        "https://www.techinterviewhandbook.org/behavioral-interview/"),
])
c(L, "Choosing your stories", "Mapping stories to the signals each question probes.", [
    hi("behavioral/course/select-choosing-responses-strategically", "Select: Choosing Responses"),
], [soft("How behavioral interviews are scored")])
c(L, "Telling a story with STAR", "Situation, task, action, result; showing scope and impact.", [
    hi("behavioral/course/deliver-telling-a-good-story", "Deliver: Telling a Good Story"),
], [soft("Choosing your stories")])
c(L, "STAR story bank", "8-10 stories: conflict, failure, influence without authority, mentoring, a decision you drove.", [
    hi("behavioral/story-builder", "Story Builder", kind="practice"),
], [hard("Telling a story with STAR")])
c(L, "The big three questions", "Tell me about yourself, why this company, why are you leaving.", [
    hi("behavioral/course/preparing-for-the-big-three-questions", "The Big Three Questions"),
], [soft("Telling a story with STAR")])
c(L, "Big tech behavioral loops", "Adapting to Amazon, Meta and Google behavioral formats.", [
    hi("behavioral/course/adapting-to-big-tech-behaviorals", "Adapting to Big Tech"),
], [soft("STAR story bank")])
c(L, "Answering questions about AI use", "Talking about how you use AI tools at work.", [
    hi("behavioral/course/answering-ai-questions", "Answering AI Questions"),
])
c(L, "Operating at staff level", "Scope, impact and the language leveling committees use.", [
    web("StaffEng: Operating at Staff", "https://staffeng.com/guides/operating-at-staff"),
    book("Staff Engineer (Will Larson)", "Part 1"),
])
c(L, "Writing engineering strategy", "Design docs, then strategy synthesized from them.", [
    web("StaffEng: Writing engineering strategy", "https://staffeng.com/guides/engineering-strategy/"),
], [soft("Operating at staff level")])
c(L, "Salary negotiation", "Anchoring, competing offers and what is negotiable.", [
    hi("salary-negotiation/introduction", "Salary Negotiation"),
    web("Tech Interview Handbook: Negotiation", "https://www.techinterviewhandbook.org/negotiation/"),
])

# ===== AI in production apps =====
P = "AI in production apps"
c(P, "How LLMs work", "Tokens, context windows, sampling and why models hallucinate.", [
    {"title": "Andrej Karpathy: Intro to Large Language Models", "kind": "video",
     "url": "https://www.youtube.com/watch?v=zjkBMFhNj_g"},
])
c(P, "Structured outputs and tool use", "JSON schema outputs, function calling and validation.", [
    web("Claude docs: Tool use", "https://platform.claude.com/docs/en/agents-and-tools/tool-use/overview"),
], [hard("How LLMs work")])
c(P, "Embeddings and vector search", "Embedding models, similarity metrics and ANN indexes.", [
    hi("system-design/deep-dives/vector-databases", "Vector Databases"),
], [soft("How LLMs work")])
c(P, "Retrieval-augmented generation", "Chunking, retrieval, reranking and contextual retrieval.", [
    web("Anthropic: Contextual Retrieval", "https://www.anthropic.com/research/contextual-retrieval"),
], [hard("Embeddings and vector search")])
c(P, "Agents and workflows", "Workflows vs agents, tool loops and when to keep it simple.", [
    web("Anthropic: Building effective agents", "https://www.anthropic.com/engineering/building-effective-agents"),
], [hard("Structured outputs and tool use")])
c(P, "Model Context Protocol", "Servers, tools, resources and how clients connect.", [
    web("Model Context Protocol: Introduction", "https://modelcontextprotocol.io/introduction"),
], [soft("Agents and workflows")])
c(P, "Evaluating LLM systems", "Eval sets, LLM-as-judge and regression testing prompts.", [
    book("AI Engineering (Chip Huyen)", "ch. 3-4"),
], [soft("Structured outputs and tool use")])


# ---------- estimated durations ----------
# Minutes for resources without an explicit duration. Measured times (hub.la lessons) always
# win; everything else is a guess so the Learn card can show a duration.
# A resource with a segment gets segment_minutes (it is shared across concepts); one
# without gets minutes for the whole resource.
MINUTES_BY_TITLE = {
    "Beyond Cracking the Coding Interview (free chapters)": 120,
    "Grind 75": 60,
    "interviewing.io mock interviews": 60,
    "Drill: a medium task in an unfamiliar open-source repo": 90,
    "Hello Interview: Story Builder": 45,
    "Jepsen: Consistency Models": 30,
    "The Raft Consensus Algorithm": 30,
    "Google SRE book: Addressing Cascading Failures": 40,
    "Google SRE book: Monitoring Distributed Systems": 30,
    "Use The Index, Luke": 60,
    "PostgreSQL docs: Concurrency Control": 40,
    "OWASP Top 10": 40,
    "The Twelve-Factor App": 30,
    "The Practical Test Pyramid": 45,
    "web.dev: Learn Accessibility": 90,
    "TkDodo: Practical React Query": 15,
    "GreatFrontEnd: Front End System Design Playbook": 30,
    "GreatFrontEnd: JavaScript coding questions": 45,
    "StaffEng: Writing engineering strategy": 30,
    "Anthropic: Building effective agents": 25,
    "Jake Archibald: In The Loop": 35,
    "Andrej Karpathy: Intro to Large Language Models": 60,
    "Staff Engineer (Will Larson)": 120,
}


def count_parts(segment):
    """Counts the parts of a segment such as "2-3 + 5": 2 + 1 = 3."""
    total = 0
    for part in segment.split(" + "):
        m = re.search(r"(\d+)-(\d+)\s*$", part)
        total += int(m[2]) - int(m[1]) + 1 if m else 1
    return total


def estimate_minutes(r):
    title, kind, seg = r["title"], r["kind"], r.get("segment", "")
    if title in MINUTES_BY_TITLE:
        return MINUTES_BY_TITLE[title]
    if title == "NeetCode 150":
        return 25 * len(seg.split(":", 1)[1].split(","))  # ~25 min per problem
    if title.startswith("Distributed Systems lecture series"):
        return 60 * count_parts(seg.split(":")[0].replace("Lectures", "").replace("Lecture", ""))
    if title == "Designing Data-Intensive Applications":
        # ~40 min per section ("ch. 9, A + B"), 120 for a whole chapter.
        return 40 * count_parts(seg.split(",", 1)[1]) if "," in seg else 120
    if title.startswith("System Design Interview Vol."):
        return 50
    if seg.startswith("ch. "):  # other books: ~60 min per chapter
        return 60 * count_parts(seg[4:])
    if title.startswith("Hello Interview:"):
        if kind == "practice":
            # System design: 45 min attempt + reading; AI coding: ~60 min build + review.
            return 75 if "/system-design/" in r["url"] else 60
        return 25
    if title.startswith("GreatFrontEnd:") and kind == "practice":
        return 60
    if title.startswith("Azure cloud design patterns:"):
        return 15
    if title.startswith(("Cloudflare:", "MDN:", "react.dev:")):
        return 15
    if kind == "reading":
        return 20
    raise AssertionError(f"no duration estimate for {kind} {title!r}")


for item in concepts:
    for r in item["resources"]:
        field = "segment_minutes" if r.get("segment") else "minutes"
        if field not in r:
            r[field] = estimate_minutes(r)


# ---------- one primary resource per kind ----------
# Resources that set is_primary themselves (hub.la links) keep it.
def mark_primary(items):
    for item in items:
        seen = set()
        for r in item["resources"]:
            if r["kind"] in seen and "is_primary" not in r:
                r["is_primary"] = False
            seen.add(r["kind"])


# The starter catalog (POST /catalog/starter) goes to other users, who have no
# hub.la account: it leaves those links out, so the next resource of the same
# kind becomes primary instead.
def is_hub(r):
    return (r.get("url") or "").startswith(HUB)


starter = [dict(item, resources=[dict(r) for r in item["resources"] if not is_hub(r)]) for item in concepts]
mark_primary(starter)
mark_primary(concepts)
for item in concepts:
    keys = [r.get("url") or (r["title"].lower(), r["kind"]) for r in item["resources"]]
    assert len(keys) == len(set(keys)), f"resource linked twice to {item['name']}"
names = [(x["area"].lower(), x["name"].lower()) for x in concepts]
assert len(names) == len(set(names)), "duplicate concept"


# ---------- review questions (catalog/questions.py) ----------
def shuffled(q):
    """Shuffles the options with a fixed seed per prompt, so every run gives the same file."""
    order = list(range(len(q["options"])))
    random.Random(q["prompt"]).shuffle(order)
    out = dict(q, options=[q["options"][i] for i in order],
               correct_options=sorted(order.index(i) for i in q["correct_options"]))
    return out


by_name = {x["name"]: x for x in concepts}
assert len(by_name) == len(concepts), "concept names must be unique to key questions by name"
unknown = sorted(set(QUESTIONS) - set(by_name))
assert not unknown, f"questions for unknown concepts: {unknown}"
for item in concepts:
    qs = QUESTIONS.get(item["name"])
    assert qs, f"no questions for {item['name']}"
    assert 2 <= len(qs) <= 3, f"{item['name']} needs 2-3 questions"
    levels = {q["level"] for q in qs}
    assert "recall" in levels and levels & {"tradeoff", "scenario"}, f"{item['name']} needs mixed levels"
    prompts = [q["prompt"].strip().lower() for q in qs]
    assert len(prompts) == len(set(prompts)), f"duplicate prompt in {item['name']}"
    for q in qs:
        n = len(q["options"])
        assert 3 <= n <= 5 and len({o.lower() for o in q["options"]}) == n, f"bad options: {q['prompt']}"
        assert q["explanation"], f"no explanation: {q['prompt']}"
        if len(q["correct_options"]) == 1:
            # The answer must not stand out as by far the longest option.
            answer = len(q["options"][q["correct_options"][0]])
            longest_wrong = max(len(o) for i, o in enumerate(q["options"]) if i not in q["correct_options"])
            assert answer <= 20 or answer <= 1.25 * longest_wrong, f"answer stands out by length: {q['prompt']}"
    item["questions"] = [shuffled(q) for q in qs]

out = pathlib.Path(__file__).with_name("interview-prep.json")
out.write_text(json.dumps({"areas": AREAS, "concepts": concepts}, indent=2, ensure_ascii=False) + "\n")
print(f"{len(concepts)} concepts, {sum(len(x['questions']) for x in concepts)} questions in {len(AREAS)} areas -> {out}")

for s_item, item in zip(starter, concepts, strict=True):
    s_item["questions"] = item["questions"]
starter_out = pathlib.Path(__file__).parent.parent / "backend/internal/starter/starter.json"
starter_out.write_text(json.dumps({"areas": AREAS, "concepts": starter}, indent=2, ensure_ascii=False) + "\n")
print(f"starter catalog without hub.la links -> {starter_out}")
