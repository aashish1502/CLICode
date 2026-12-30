package syntax

import (
	"strings"

	"github.com/alecthomas/chroma/v2/lexers"
)

// Words lists what a language offers for completion: names that can be written
// anywhere, and members, which follow a dot. It covers what solutions tend to
// use, not everything there is. Both are nil for a language without a list.
func Words(language string) (names, members []string) {
	lexer := lexers.Get(language)
	if language == "" || lexer == nil {
		return nil, nil
	}
	list, ok := words[lexer.Config().Name]
	if !ok {
		return nil, nil
	}
	return list.names, list.members
}

type wordList struct{ names, members []string }

func list(names, members string) wordList {
	return wordList{strings.Fields(names), strings.Fields(members)}
}

// words is keyed by the lexer's name, so "python" and "python3" share a list.
var words = map[string]wordList{
	"Python": list(`
		and as assert break class continue def del elif else except False finally for from
		global if import in is lambda None nonlocal not or pass raise return True try while
		with yield self
		abs all any bool chr dict divmod enumerate filter float frozenset hash input int
		isinstance iter len list map max min next ord pow print range reversed round set
		sorted str sum super tuple type zip
		collections defaultdict Counter deque OrderedDict heapq heappush heappop heapify
		itertools accumulate combinations permutations functools lru_cache cache bisect
		bisect_left bisect_right math inf List Dict Set Tuple Optional ListNode TreeNode
		Exception ValueError`, `
		append appendleft add clear copy count difference discard endswith extend find get
		index insert intersection isalnum isalpha isdigit islower isupper items join keys
		lower lstrip pop popleft popitem remove replace reverse rstrip setdefault sort split
		startswith strip union update upper values most_common
		val next left right`),

	"C++": list(`
		auto bool break case catch char class const constexpr continue default delete do
		double else enum explicit false float for if inline int long namespace new nullptr
		operator override private protected public return short signed sizeof static struct
		switch template this throw true try typedef typename unsigned using virtual void while
		include std vector string unordered_map unordered_set map set multiset queue
		priority_queue stack deque pair tuple array bitset greater less function make_pair
		make_tuple tie min max swap sort reverse accumulate lower_bound upper_bound
		binary_search next_permutation unique abs gcd to_string stoi stoll INT_MAX INT_MIN
		LLONG_MAX LLONG_MIN size_t ListNode TreeNode cout cin endl`, `
		push_back emplace_back pop_back push emplace pop front back top begin end rbegin rend
		size empty clear insert erase find count contains substr append length resize reserve
		assign first second lower_bound upper_bound
		val next left right`),

	"Java": list(`
		abstract boolean break byte case catch char class continue default do double else enum
		extends false final finally float for if implements import instanceof int interface
		long new null private protected public return short static super switch this throw
		throws true try void while
		String StringBuilder Integer Long Double Boolean Character Math Arrays Collections
		List ArrayList LinkedList Map HashMap LinkedHashMap TreeMap Set HashSet LinkedHashSet
		TreeSet Queue Deque ArrayDeque PriorityQueue Stack Iterator Comparator Object Override
		ListNode TreeNode System`, `
		add addAll addFirst addLast append asList charAt clear compareTo contains containsKey
		containsValue copyOf copyOfRange deleteCharAt entrySet equals fill get getKey
		getOrDefault getValue indexOf insert isEmpty iterator join keySet length max merge min
		offer parseInt peek peekFirst peekLast poll pollFirst pollLast pop push put
		putIfAbsent remove removeFirst removeLast replace reverse set setCharAt size sort
		split stream substring toArray toCharArray toLowerCase toString toUpperCase trim
		valueOf values MAX_VALUE MIN_VALUE
		val next left right`),

	"Go": list(`
		break case chan const continue default defer else fallthrough for func go goto if
		import interface map package range return select struct switch type var
		append bool byte cap clear close copy delete error false float64 int int32 int64 len
		make max min new nil panic print println rune string true uint uint64
		fmt math sort strings strconv slices heap bytes unicode errors ListNode TreeNode`, `
		Println Printf Sprintf Errorf MaxInt MinInt MaxInt32 MinInt32 Abs Max Min Sqrt Inf
		Ints Strings Slice Sort Search Reverse Contains Fields Join Repeat Replace Split
		ToLower ToUpper TrimSpace Builder WriteByte WriteRune WriteString String Itoa Atoi
		Init Push Pop Fix Len Less Swap
		Val Next Left Right`),
}
