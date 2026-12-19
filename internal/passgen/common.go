package passgen

// commonPasswords is a short list of very common passwords (rank order,
// lowercase), compiled from widely published "most common passwords" lists.
// It's a small stand-in for zxcvbn's frequency lists: anything matching it
// is scored by rank, not by length.
var commonPasswords = []string{
	"123456", "password", "123456789", "12345678", "12345", "qwerty", "1234567", "111111",
	"123123", "abc123", "1234567890", "1234", "password1", "iloveyou", "000000", "qwerty123",
	"1q2w3e4r", "admin", "qwertyuiop", "654321", "555555", "lovely", "7777777", "welcome",
	"888888", "princess", "dragon", "123qwe", "sunshine", "666666", "football", "monkey",
	"letmein", "baseball", "master", "shadow", "superman", "michael", "trustno1", "passw0rd",
	"charlie", "jordan", "jennifer", "hunter", "freedom", "whatever", "qazwsx", "ninja",
	"mustang", "starwars", "access", "flower", "hello", "loveme", "zaq1zaq1", "batman",
	"secret", "login", "solo", "121212", "donald", "ashley", "bailey", "michelle",
	"computer", "tigger", "pepper", "summer", "winter", "spring", "autumn", "cookie",
	"chocolate", "butterfly", "liverpool", "arsenal", "chelsea", "soccer", "hockey", "killer",
	"george", "thomas", "robert", "daniel", "andrew", "joshua", "matthew", "jessica",
	"maggie", "buster", "ginger", "orange", "banana", "purple", "silver", "golden",
	"diamond", "angel", "angels", "family", "forever", "friends", "internet", "samsung",
	"google", "apple", "microsoft", "windows", "linux", "test", "test123", "guest",
	"default", "changeme", "root", "toor", "pass", "pass123", "passwort", "motdepasse",
	"contraseña", "senha", "parola", "haslo", "qwertz", "azerty", "asdfgh", "asdfghjkl",
	"zxcvbnm", "1qaz2wsx", "q1w2e3r4", "p@ssw0rd", "p@ssword", "welcome1", "admin123", "letmein1",
	"iloveu", "love", "lover", "baby", "babygirl", "princess1", "rockyou", "monkey1",
	"bangladesh", "dhaka", "pakistan", "india", "london", "paris", "berlin", "newyork",
}

var commonRank = func() map[string]int {
	m := make(map[string]int, len(commonPasswords))
	for i, p := range commonPasswords {
		if _, ok := m[p]; !ok {
			m[p] = i
		}
	}
	return m
}()
