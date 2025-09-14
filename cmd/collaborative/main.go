package main

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

// CellUpdate 单元格更新操作
type CellUpdate struct {
	Row     int    `json:"row"`
	Col     int    `json:"col"`
	Value   string `json:"value"`
	UserID  string `json:"userId"`
	Version int64  `json:"version"` // 时间戳用于 LWW
	OpType  string `json:"opType"`  // 操作类型: enter, leave, update
}

// Client 客户端连接信息
type Client struct {
	Conn        *websocket.Conn
	UserID      string
	SpreadsheetID string
}

// SpreadsheetServer 协同表格服务器
type SpreadsheetServer struct {
	redisClient *redis.Client
	clients     map[*websocket.Conn]*Client
	clientsMu   sync.Mutex
}

func NewSpreadsheetServer(redisAddr string) *SpreadsheetServer {
	return &SpreadsheetServer{
		redisClient: redis.NewClient(&redis.Options{
			Addr: redisAddr,
		}),
		clients: make(map[*websocket.Conn]*Client),
	}
}

func (s *SpreadsheetServer) handleWebSocket(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	client := &Client{
		Conn:        conn,
		UserID:      "anonymous",
		SpreadsheetID: c.Query("spreadsheetId"),
	}

	s.clientsMu.Lock()
	s.clients[conn] = client
	s.clientsMu.Unlock()

	// 设置Pong处理器
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		return nil
	})

	// 设置初始读取超时
	conn.SetReadDeadline(time.Now().Add(90 * time.Second))

	// 启动心跳协程
	go s.startPing(client)

	// 订阅 Redis 频道
	pubsub := s.redisClient.Subscribe(context.Background(), "spreadsheet_updates")
	defer pubsub.Close()

	// 启动 goroutine 接收 Redis 消息
	go s.handleRedisMessages(conn, pubsub)

	// 处理 WebSocket 消息
	for {
		var update CellUpdate
		err := conn.ReadJSON(&update)
		if err != nil {
			// 检查错误类型
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				log.Printf("Connection timeout: %v", client.UserID)
			} else if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error: %v", err)
			}
			break
		}

		// 重置读取超时（每次成功读取消息后）
		conn.SetReadDeadline(time.Now().Add(90 * time.Second))

		// 设置版本时间戳
		if update.Version == 0 {
			update.Version = time.Now().UnixNano()
		}

		// 根据操作类型决定是否发布到 Redis
		// 只有内容更新才需要广播给其他用户
		if update.OpType == "update" {
			// 发布到 Redis
			if err := s.publishUpdate(update); err != nil {
				log.Printf("Publish error: %v", err)
			}
		} else {
			// 对于进入/离开单元格操作，只在服务端记录日志
			log.Printf("User %s %s cell [%d,%d]", update.UserID, update.OpType, update.Row, update.Col)
		}
	}

	// 连接关闭，清理资源
	s.clientsMu.Lock()
	delete(s.clients, conn)
	s.clientsMu.Unlock()
}

func (s *SpreadsheetServer) publishUpdate(update CellUpdate) error {
	data, err := json.Marshal(update)
	if err != nil {
		return err
	}

	return s.redisClient.Publish(context.Background(), "spreadsheet_updates", data).Err()
}

func (s *SpreadsheetServer) handleRedisMessages(conn *websocket.Conn, pubsub *redis.PubSub) {
	ch := pubsub.Channel()
	for msg := range ch {
		var update CellUpdate
		if err := json.Unmarshal([]byte(msg.Payload), &update); err != nil {
			log.Printf("Unmarshal error: %v", err)
			continue
		}

		log.Printf("Received update: %v", update)

		// 发送给客户端
		if err := conn.WriteJSON(update); err != nil {
			log.Printf("Write error: %v", err)
			break
		}
	}
}

// startPing 启动心跳协程，定期发送 Ping 消息
func (s *SpreadsheetServer) startPing(client *Client) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.clientsMu.Lock()
			_, exists := s.clients[client.Conn]
			s.clientsMu.Unlock()

			if !exists {
				return // 客户端已断开连接
			}

			// 发送 Ping 消息
			if err := client.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				log.Printf("Ping error: %v", err)
				return
			}
		}
	}
}

func main() {
	server := NewSpreadsheetServer("localhost:6379")

	r := gin.Default()

	r.GET("/ws", server.handleWebSocket)

	// 简单的前端页面
	r.GET("/", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(`
			<!DOCTYPE html>
			<html>
			<head>
				<title>Collaborative Spreadsheet</title>
				<style>
					.spreadsheet {
						display: grid;
						grid-template-columns: repeat(10, 100px);
						gap: 1px;
					}
					.cell {
						border: 1px solid #ccc;
						padding: 8px;
						min-height: 30px;
					}
					.cell:focus {
						outline: 2px solid blue;
					}
				</style>
			</head>
			<body>
				<h1>Collaborative Spreadsheet</h1>
				<div id="spreadsheet" class="spreadsheet"></div>
				<script>
					const ws = new WebSocket('ws://' + window.location.host + '/ws');
					const spreadsheet = document.getElementById('spreadsheet');
					const cells = new Map();

					// 创建 10x10 表格
					for (let row = 0; row < 10; row++) {
						for (let col = 0; col < 10; col++) {
							const cell = document.createElement('div');
							cell.className = 'cell';
							cell.contentEditable = true;
							cell.dataset.row = row;
							cell.dataset.col = col;

							let lastValue = '';

						cell.addEventListener('focus', (e) => {
							const target = e.target;
								lastValue = target.textContent;
							const update = {
								row: parseInt(target.dataset.row),
								col: parseInt(target.dataset.col),
								value: target.textContent,
								userId: 'user_' + Math.random().toString(36).substr(2, 9),
								version: Date.now(),
								opType: 'enter'
							};
							ws.send(JSON.stringify(update));
						});

						cell.addEventListener('blur', (e) => {
								const target = e.target;
								const update = {
									row: parseInt(target.dataset.row),
									col: parseInt(target.dataset.col),
									value: target.textContent,
									userId: 'user_' + Math.random().toString(36).substr(2, 9),
									version: Date.now(),
								opType: target.textContent !== lastValue ? 'update' : 'leave'
								};
								ws.send(JSON.stringify(update));
							});

							spreadsheet.appendChild(cell);
							cells.set(row + ',' + col, cell);
						}
					}

					ws.onmessage = (event) => {
						const update = JSON.parse(event.data);
						const cellKey = update.row + ',' + update.col;
						const cell = cells.get(cellKey);

						if (cell && cell.textContent !== update.value) {
							cell.textContent = update.value;
						}
					};

					ws.onopen = () => {
						console.log('Connected to collaborative spreadsheet');
					};
				</script>
			</body>
			</html>
		`))
	})

	log.Println("Server starting on :8080")
	if err := r.Run(":8080"); err != nil {
		log.Fatal(err)
	}
}
