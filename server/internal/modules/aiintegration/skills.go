package aiintegration

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v3"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/response"
)

var skillNamePattern = regexp.MustCompile(`^[a-z0-9-]+$`)

type SkillSummary struct {
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description" yaml:"description"`
}

type Skill struct {
	SkillSummary
	Content string `json:"content"`
}

type SkillName struct {
	Name string `json:"name"`
}

func (q SkillName) Validate() error {
	if !skillNamePattern.MatchString(q.Name) {
		return apperror.Invalid("skill name must contain only lowercase letters, digits and hyphens")
	}
	return nil
}

type Skills struct{ directory string }

func NewSkills(directory string) Skills { return Skills{directory: directory} }

func parseSkill(data []byte, directory string) (Skill, error) {
	lines := bytes.Split(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("\n"))
	if len(lines) < 3 || string(lines[0]) != "---" {
		return Skill{}, errors.New("missing skill frontmatter")
	}
	for i := 1; i < len(lines); i++ {
		if string(lines[i]) != "---" {
			continue
		}
		var summary SkillSummary
		if err := yaml.Unmarshal(bytes.Join(lines[1:i], []byte("\n")), &summary); err != nil {
			return Skill{}, err
		}
		summary.Description = strings.TrimSpace(summary.Description)
		if summary.Name != directory || summary.Description == "" {
			return Skill{}, errors.New("skill name must match its directory and description must be present")
		}
		return Skill{SkillSummary: summary, Content: string(data)}, nil
	}
	return Skill{}, errors.New("unclosed skill frontmatter")
}

func readSkill(root *os.Root, name string) (Skill, error) {
	filename := path.Join(name, "SKILL.md")
	info, err := root.Stat(filename)
	if err != nil {
		return Skill{}, err
	}
	if !info.Mode().IsRegular() {
		return Skill{}, errors.New("SKILL.md must be a regular file")
	}
	data, err := root.ReadFile(filename)
	if err != nil {
		return Skill{}, err
	}
	return parseSkill(data, name)
}

func (s Skills) List() ([]SkillSummary, error) {
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	items := make([]SkillSummary, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !skillNamePattern.MatchString(entry.Name()) {
			continue
		}
		skill, err := readSkill(root, entry.Name())
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read skill %q: %w", entry.Name(), err)
		}
		items = append(items, skill.SkillSummary)
	}
	return items, nil
}

func (s Skills) Get(name string) (Skill, error) {
	if err := (SkillName{Name: name}).Validate(); err != nil {
		return Skill{}, err
	}
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return Skill{}, err
	}
	defer root.Close()
	skill, err := readSkill(root, name)
	if errors.Is(err, fs.ErrNotExist) {
		return Skill{}, apperror.NotFound("skill not found")
	}
	return skill, err
}

type skillList struct {
	Items []SkillSummary `json:"items"`
}

func (s Skills) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/skills", func(c *gin.Context) {
		items, err := s.List()
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, skillList{Items: items})
	})
	group.GET("/skills/:name", func(c *gin.Context) {
		skill, err := s.Get(c.Param("name"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, skill)
	})
}
