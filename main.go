package main

import (
	"bufio"
	"bytes"
	"encoding/gob"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aliaizad72/pokedexcli/internal/pokecache"
)

func cleanInput(text string) []string {
	var cleaned []string
	for _, s := range strings.Fields(text) {
		cleaned = append(cleaned, strings.ToLower(strings.Trim(s, " ")))
	}
	return cleaned
}

type cliCommand struct {
	name        string
	description string
	callback    func(...string) error
}

type commandConfig struct {
	Next     string
	Previous string
}

func commandExit(args ...string) error {
	fmt.Println("Closing the Pokedex... Goodbye!")
	os.Exit(0)
	return nil
}

func commandHelp(args ...string) error {
	fmt.Println("Welcome to the Pokedex!")
	fmt.Printf("Usage:\n\n\n")
	for s, command := range commands {
		fmt.Printf("%v: %v\n", s, command.description)
	}
	return nil
}

func commandMap(args ...string) error {
	err := printMap(nextOffset)
	if err != nil {
		return fmt.Errorf("error when printing map: %v", err)
	}
	currentOffset = nextOffset
	nextOffset += 20
	return nil
}

func commandMapb(args ...string) error {
	if currentOffset == 0 {
		return fmt.Errorf("no pages to go back to")
	}
	previousOffset := currentOffset - 20
	err := printMap(previousOffset)
	if err != nil {
		return fmt.Errorf("error when printing map: %v", err)
	}
	currentOffset = previousOffset
	nextOffset = currentOffset + 20
	return nil
}

func readFromCache(key string) bool {
	bytes, ok := cache.Get(key)
	if ok {
		str := strings.ReplaceAll(string(bytes), " ", "\n")
		fmt.Printf("%s", str)
	}
	return ok
}

func commandExplore(args ...string) error {
	if len(args) == 0 {
		fmt.Println("Please input area name to explore!")
		return nil
	}

	endpoint := locationArea + fmt.Sprintf("/%v", args[0])

	ok := readFromCache(endpoint)
	if ok {
		return nil
	}

	var jsonStruct locationPokemons
	err := getEndpoint(endpoint, &jsonStruct)
	if err != nil {
		return fmt.Errorf("error while pinging endpoint for explore: %v", err)
	}
	var pokemons string
	for _, p := range jsonStruct.PokemonEncounters {
		pokemons += p.Pokemon.Name + " "
		fmt.Println(p.Pokemon.Name)
	}
	cache.Add(endpoint, []byte(pokemons))

	return nil
}

func catchPokemon(pokemon Pokemon) bool {
	caught := rand.Intn(646) > pokemon.BaseExperience
	if caught {
		pokedex[pokemon.Name] = pokemon
		fmt.Printf("%v was caught!\n", pokemon.Name)
	} else {
		fmt.Printf("%v escaped!\n", pokemon.Name)
	}
	return caught
}

func commandCatch(args ...string) error {
	if len(args) == 0 {
		fmt.Println("Please input pokemon name!")
		return nil
	}

	pokemonName := args[0]
	_, ok := pokedex[pokemonName]
	if ok {
		fmt.Printf("You already caught %v!\n", pokemonName)
		return nil
	}

	fmt.Printf("Throwing a Pokeball at %v...\n", pokemonName)
	endpoint := baseUrl + fmt.Sprintf("/pokemon/%v", pokemonName)

	var pokemon Pokemon
	data, ok := cache.Get(endpoint)
	if ok {
		err := gob.NewDecoder(bytes.NewBuffer(data)).Decode(&pokemon)
		if err != nil {
			return fmt.Errorf("error while decoding from cache: %v", err)
		}
		catchPokemon(pokemon)
		return nil
	}

	err := getEndpoint(endpoint, &pokemon)
	if err != nil {
		return fmt.Errorf("error while pinging endpoint for pokemon: %v", err)
	}

	var buf bytes.Buffer
	enc := gob.NewEncoder(&buf)
	err = enc.Encode(pokemon)
	if err != nil {
		return fmt.Errorf("error while encoding pokemon struct: %v", err)
	}
	catchPokemon(pokemon)
	cache.Add(endpoint, buf.Bytes())
	return nil
}

func commandInspect(args ...string) error {
	if len(args) == 0 {
		fmt.Println("Please input pokemon name!")
		return nil
	}

	pokemonName := args[0]
	pokemon, ok := pokedex[pokemonName]
	if !ok {
		fmt.Printf("You have not caught %v!\n", pokemonName)
		return nil
	}

	fmt.Printf("Name: %v\n", pokemon.Name)
	fmt.Printf("Height: %v\n", pokemon.Height)
	fmt.Printf("Weight: %v\n", pokemon.Weight)

	fmt.Println("Stats:")
	for _, s := range pokemon.Stats {
		fmt.Printf("\t-%v: %v\n", s.Stat.Name, s.BaseStat)
	}

	fmt.Println("Types:")
	for _, t := range pokemon.Types {
		fmt.Printf("\t- %v\n", t.Type.Name)
	}
	return nil
}

func commandPokedex(args ...string) error {
	fmt.Println("Your Pokedex:")
	for pokemonName, _ := range pokedex {
		fmt.Printf("  - %v\n", pokemonName)
	}
	return nil
}

var commands = map[string]cliCommand{
	"exit": {
		name:        "exit",
		description: "Exit the Pokedex",
		callback:    commandExit,
	},
	"map": {
		name:        "map",
		description: "shows a list of Pokemon location-areas",
		callback:    commandMap,
	},
	"mapb": {
		name:        "mapb",
		description: "move back 1 page of the lists of Pokemon location-areas",
		callback:    commandMapb,
	},
	"explore": {
		name:        "explore",
		description: "Explore pokemons in an area",
		callback:    commandExplore,
	},
	"catch": {
		name:        "catch",
		description: "attempt to catch a pokemon",
		callback:    commandCatch,
	},
	"inspect": {
		name:        "inspect",
		description: "inspect a pokemon from your pokedex",
		callback:    commandInspect,
	},
	"pokedex": {
		name:        "pokedex",
		description: "list the pokemons in your pokedex",
		callback:    commandPokedex,
	},
}

type Pokemon struct {
	Name           string `json:"name"`
	BaseExperience int    `json:"base_experience"`
	Height         int    `json:"height"`
	Weight         int    `json:"weight"`
	Stats          []struct {
		BaseStat int `json:"base_stat"`
		Effort   int `json:"effort"`
		Stat     struct {
			Name string `json:"name"`
		} `json:"stat"`
	} `json:"stats"`
	Types []struct {
		Type struct {
			Name string `json:"name"`
		} `json:"type"`
	} `json:"types"`
}

type locationAreaMap struct {
	Results []struct {
		Name string `json:"name"`
	} `json:"results"`
}
type locationPokemons struct {
	PokemonEncounters []struct {
		Pokemon struct {
			Name string `json:"name"`
		} `json:"pokemon"`
	} `json:"pokemon_encounters"`
}

func getEndpoint[T any](endpoint string, jsonStruct *T) error {
	resp, err := http.Get(endpoint)
	if err != nil {
		return fmt.Errorf("error when fetching location areas: %v", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("404 not found for endpoint: %v", endpoint)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("error when reading the response body: %v", err)
	}

	err = json.Unmarshal(data, jsonStruct)
	if err != nil {
		return fmt.Errorf("error when unmarshalling the response body: %v", err)
	}

	return nil
}

func printMap(offset int) error {
	endpoint := locationArea + fmt.Sprintf("/?offset=%v", offset)

	ok := readFromCache(endpoint)
	if ok {
		return nil
	}

	var maps locationAreaMap
	err := getEndpoint(endpoint, &maps)
	if err != nil {
		return fmt.Errorf("error while pinging endpoint for area map %v", err)
	}

	var locations string
	for _, r := range maps.Results {
		locations += r.Name + " "
		fmt.Println(r.Name)
	}
	cache.Add(endpoint, []byte(locations))

	return nil
}

const baseUrl = "https://pokeapi.co/api/v2"
const locationArea = baseUrl + "/location-area"

var cache = pokecache.NewCache(5 * time.Minute)
var currentOffset = 0
var nextOffset = 0
var pokedex = make(map[string]Pokemon)

func sanitizeInput(input string) (string, []string) {
	arr := strings.Fields(input)
	return arr[0], arr[1:]
}

func main() {
	commands["help"] = cliCommand{
		name:        "help",
		description: "Displays a help message",
		callback:    commandHelp,
	}
	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("Pokedex > ")
		scanner.Scan()
		input := scanner.Text()
		if input == "" {
			continue
		}
		inputCommand, inputArgs := sanitizeInput(input)
		command, ok := commands[inputCommand]
		if !ok {
			fmt.Println("Unknown command")
			continue
		}
		err := command.callback(inputArgs...)
		if err != nil {
			fmt.Println(fmt.Sprintf("Error occured: %v", err))
		}
	}
}
