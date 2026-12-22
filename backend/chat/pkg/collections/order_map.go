package collections

// OrderedMap은 키의 삽입 순서를 보장하는 맵입니다.
// 내부적으로 빠른 조회를 위해 map을, 순서 유지를 위해 slice를 사용합니다.
// 이 구현은 동시성(concurrency)에 안전하지 않으므로, 고루틴 환경에서 사용 시에는 외부에서 뮤텍스 등으로 보호해야 합니다.
type OrderedMap[K comparable, V any] struct {
	keys []K
	data map[K]V
}

// NewOrderedMap은 새로운 OrderedMap 인스턴스를 생성하여 반환합니다.
func NewOrderedMap[K comparable, V any]() *OrderedMap[K, V] {
	return &OrderedMap[K, V]{
		keys: make([]K, 0),
		data: make(map[K]V),
	}
}

// Set은 키-값 쌍을 추가하거나 업데이트합니다.
// 키가 새로우면 순서의 맨 끝에 추가됩니다.
// 키가 이미 존재하면 값만 업데이트되고 순서는 변경되지 않습니다.
func (om *OrderedMap[K, V]) Set(key K, value V) {
	if _, exists := om.data[key]; !exists {
		om.keys = append(om.keys, key)
	}
	om.data[key] = value
}

// Get은 키를 사용하여 값을 조회합니다.
// 값과 키의 존재 여부를 나타내는 bool 값을 반환합니다.
func (om *OrderedMap[K, V]) Get(key K) (V, bool) {
	val, ok := om.data[key]
	return val, ok
}

// Delete는 키-값 쌍을 삭제합니다.
// 참고: 이 연산은 슬라이스에서 키를 찾아 제거해야 하므로 시간 복잡도가 O(N)입니다.
func (om *OrderedMap[K, V]) Delete(key K) bool {
	if _, exists := om.data[key]; !exists {
		return false
	}

	// 맵에서 삭제
	delete(om.data, key)

	// 슬라이스에서 삭제 (O(N) 연산)
	for i, k := range om.keys {
		if k == key {
			om.keys = append(om.keys[:i], om.keys[i+1:]...)
			break
		}
	}
	return true
}

// Keys는 삽입 순서대로 정렬된 키의 슬라이스를 반환합니다.
// 내부 슬라이스의 수정을 방지하기 위해 복사본을 반환합니다.
func (om *OrderedMap[K, V]) Keys() []K {
	keyCopy := make([]K, len(om.keys))
	copy(keyCopy, om.keys)
	return keyCopy
}

// Values는 키의 삽입 순서대로 정렬된 값의 슬라이스를 반환합니다.
func (om *OrderedMap[K, V]) Values() []V {
	values := make([]V, 0, len(om.keys))
	for _, key := range om.keys {
		values = append(values, om.data[key])
	}
	return values
}

// ForEach는 맵의 각 아이템을 삽입 순서대로 순회하며,
// 각 키-값 쌍에 대해 제공된 콜백 함수를 실행합니다.
func (om *OrderedMap[K, V]) ForEach(f func(key K, value V)) {
	for _, key := range om.keys {
		f(key, om.data[key])
	}
}

// Len은 맵에 저장된 아이템의 개수를 반환합니다.
func (om *OrderedMap[K, V]) Len() int {
	return len(om.keys)
}
