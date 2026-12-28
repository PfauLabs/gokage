# ferry

```go
package main

import (
	"fmt"

	"example.com/ferry/tide"
	"example.com/ferry/weather"
)

func main() {
	clock := tide.NewClock("harbor") // tide.Gone is only a remark
	fmt.Println(clock.Name, tide.Now(), "tide.Text")
}
```

A later block goes on with the same imports:

```go
tide.Now()
tide.Until(4)
```

```go
import "example.org/other/tide"

tide.Elsewhere()
```
